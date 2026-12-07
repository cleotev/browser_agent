# M4 project plan: LBA, the feature-complete prototype

Status: Phase 7 (2026-11-29). Filed on GitHub (section 12). The sign-off page waits for the approval of the person (section 13).

Status of 2026-12-03: the intake #402 is filed (sections 4, 9.8, 11.2, and 12): the person approved its proposals (Q1 to Q7), the Phase 5.5 review checked the ten drafts, and the ten issues are on the board. Sign-off page v2 waits for the approval of the person (section 13).

PLAN_STAGE: done

Source: `BROWSER_AGENT_SPEC.md` draft 0.3, section 5 (the P1 tools), section 10 (T11 to T16, T22), section 13, item 4, section 16 (the P1 schemas), and section 18.1 (the P1 rows). `main` is at a672bd5 (M2.2 merged, with the first M3 fixes).

Board: [P14: LBA M4 prototype (#14)](https://github.com/users/cleotev/projects/14), made on 2026-11-25. Slug: `P14-lba-m4`.

Authority: on 2026-11-25 the person wrote "accept all your recs- full auth to compelte planning with your choices". Each gate after Phase 1 records the choice of the planner. The person approves the sign-off page in words (Phase 7).

Test levels: spec section 10.1 applies to all M4 work.

Start with TBDs: M3 (board P13) is in progress on 2026-11-25. M4 gets parts of its scope from M3 (section 4). As in the M3 plan, each TBD has an owner and a close condition, and no issue with a TBD in its contract goes to GitHub.

## 1. Umbrella sentence (approved 2026-11-25)

Add the eight P1 tools (`form_fill`, `console_read`, `network_read`, `file_upload`, `eval_js` off by default, `record_gif`, `downloads_list`, and `clipboard`), the M4 items that the spec defers, and the M4 fixes from the M3 findings, so that T11 to T16 and T22 pass on a scratch Chrome, T10, T20, and T7 hold for each P1 call, the tool list stays under 3,000 tokens (R5), and the author has a fully working prototype.

## 2. Use case registry (frozen 2026-11-25)

Tags:
- `in`: in M4 scope.
- `TBD-n`: the scope depends on an M3 output (section 4).
- `smoke`: safe to run on the real Chrome profile of the user ("prod"). "dev" is a scratch Chrome, as in the M2.2 and M3 plans. `smoke` means a read-only path on a local test page. A use case with no `smoke` tag is `prod-smoke: no`: it changes the real clipboard, sends a real file, needs a config change, or is a dev-only check.

### 2.1 The P1 tools

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC1 | As a model, I set the fields of a form with one `form_fill` call, and I give `{"secret": "<Key>"}` for a password field, so that each field is set and the result and the logs show no value (T11). | 5, 6 item 5.3, T11 | `in`, `smoke` |
| UC2 | As a model, when one field of a `form_fill` fails (a stale ref, a covered field, a field that is not a text field), the result names each field and its error, so that I can send only the fields that failed. | T11 | `in` |
| UC3 | As a model, I read the console errors of a page with `console_read`, so that I get the error text with a size cap (T12). | T12, 18.1 | `in`, `smoke` |
| UC4 | As a model, I list the requests of a page with `network_read`, so that I see each request, and the values of `Authorization` and of the cookie headers are masked (T13). | T13, 18.1 | `in`, `smoke` |
| UC5 | As a model, I give a file to a file input with `file_upload`, so that the page gets a file that the user allowed (T14). | T14, 18.1 | `in` |
| UC6 | As the user, a `file_upload` of a file in a credential folder (`~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.config/lba`, `~/Library/Keychains`, the `secrets_file`) returns `path_blocked` with its source, so that no credential leaves the computer (T14). | T14 | `in` |
| UC7 | As the user, `eval_js` is not in the tool list and a call is refused while it is off (the default), and it runs only after I turn it on, so that a model cannot run page script without my word (T15). | 5 rule 8, T15 | `in` |
| UC8 | As a model, I record a short task with `record_gif`, so that a GIF is saved and the result names its file path (T16). | T16, 18.1 | `in`, `smoke` |
| UC9 | As a model, I list the downloads with `downloads_list`, so that I get `name`, `path`, `url`, and `state` of each download (T22). | 16, T22 | `in`, `smoke` |
| UC10 | As a model, I write text to the clipboard and read it with `clipboard`, and a `read` asks the user first, so that clipboard data from outside the browser does not reach me with no word of the user (T22). | 16, 18 item 13, T22 | `in` |
| UC11 | As a model, the copy, cut, and paste chords (`Meta` with `c`, `x`, `v`) work through `act` `key`, and the copy chord on a field with a secret returns `secret_visible`, so that clipboard tasks work and no secret goes to the clipboard (D53). | 6 item 5.8, 17.4 Protected actions item 13 | `in` |

### 2.2 Rules that each P1 tool keeps

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC12 | As the user, the site permission and the block lists decide each P1 call that reads or changes a page, so that a P1 tool is no way past them. | 6 items 1 and 3 | `in` |
| UC13 | As the user, after a `type_secret`, `console_read` and `network_read` mask the value, `eval_js` returns `secret_visible`, and `record_gif` takes no frame while `screenshot` would return `secret_visible` (it counts in `skipped`), so that the read-back rule holds for each reader (T7). Amended on 2026-11-29 (AM66). | 6 item 5.8 | `in` |
| UC14 | As the user, each P1 result that holds page content is in a `page` block with `untrusted: true` and goes through the injection detector, so that console text, request data, and script results are data and not instructions (T24). | 6 item 12 | `in` |
| UC15 | As the author, each P1 tool sends only the CDP commands of its row in section 18.1, `Runtime` and `Log` are off after the call, also after the time limit, and `Network` stays on for a listening tab until an end of D20, so that T20 holds (spec :683). Amended on 2026-11-29 (AM66). | 18.1, :683 | `in` |
| UC16 | As the author, each P1 call has a `start` and an `end` line in the audit log, and the text arguments are masked (form values, clipboard text, script source), so that T10 holds for the P1 calls. | T10, 17.1 Audit mask | `in` |
| UC17 | As the author, the tool list with each default P1 tool on stays under 3,000 tokens, also with screenshots on, so that R5 holds. `make toolsize` measures it. | 5 rule 7, R5 | `in`, `TBD-2` |
| UC18 | As a model, each P1 call with bad arguments gets `bad_args` with the exact fix, and the loop breaker counts P1 calls as for P0 calls. | 5 rules 2 to 4 | `in` |

### 2.3 T22 and the earlier tests

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC19 | As the author, T22 runs in full as gate rows on local test pages (drag, dialogs, a frame from another site, a new-target link, the popup with `window.opener`, `clipboard`, `downloads_list`, `hand_over` with a reason, and `not_attachable` on `chrome://`), so that each action works. | T22 | `in` |
| UC20 | As the author, the M1, M2.1, M2.2 gate targets pass on the M4 code, so that M4 breaks no earlier test (as G3 of M2.2). | 13 | `in` |
| UC21 | As the author, I run again through the M3 runner the T23 tasks that failed with the cause `missing_action`, so that each of those categories (files, clipboard, downloads) has a tool path. | T23 | `in`, `TBD-1` |

### 2.4 Scope from M3

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC22 | As the author, each `m3-finding` issue with the proposed milestone M4 is fixed in M4, so that no M3 fault stays. | #370 | `in`, `TBD-1` |
| UC23 | As the author, each deferred M2.1 feature (the link URL on `read_page` items, an echo of the target in the `act` result, a snapshot diff) is built or deferred again from the M3 evidence, so that the choice has data. | #370, M3 plan D25 | `in`, `TBD-1` |

### 2.5 Housekeeping

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC24 | As the author, the public suffix list snapshot is new at the milestone (ruling R18), so that site matches use current data. | CLAUDE.md | `in` |
| UC25 | As the author, the spec, `CLAUDE.md`, `docs/DEV_SETUP.md`, and `SPEC_SUMMARY.html` say what M4 built, with dates and records, so that the next milestone starts from true text. | CLAUDE.md | `in` |

### 2.6 Edge cases (accepted 2026-11-25)

| ID | Use case | Tags |
|---|---|---|
| UC26 | As the user, the kill switch and Stop end a `record_gif` that records and a `network_read` that listens, and a `console_read` holds no domain after its call, so that no tool keeps a domain on after a stop. Amended on 2026-11-29 (AM66). | `in` |
| UC27 | As a model, `downloads_list` shows only the downloads of the agent tabs of my client, so that I see no download of the user or of another client. | `in` |
| UC28 | As a model, `downloads_list` shows a declined or held download with its state, so that I know why a file is not there. | `in` |
| UC29 | As the user, `file_upload` is a protected action that asks first, or it takes only files in an allow folder of the config, so that a model cannot send a file that I did not choose. The mechanism is a Phase 2 decision (D25: a prompt for each upload). | `in` |

### 2.7 Deferred

| Item | To |
|---|---|
| Packaging for others, the Chrome Web Store, Homebrew. The file access setting of a packed extension for `file_upload` (research, chrome-apis 10). | M5 |
| The relay, the account link, and the secure secret store. | M6 |
| Clipboard data that is not text (images, files). | Later |
| Response bodies and request bodies in `network_read` (D20). | Later |
| An organization ban of a P1 tool through the policy file (research Q16). | M5 |
| UC30 of the draft: `network_read` sees the requests of the page load. Decided by D20 (the DevTools pattern: listen, then load again). | Closed |

## 3. Milestones (2026-11-25)

| Milestone | Lane | Use cases | Exit |
|---|---|---|---|
| M-A | dev | UC1 to UC7, UC9, UC12 to UC18, UC27, UC28, UC29 | The contract, the investigation, and the five tools `form_fill`, `file_upload`, `console_read`, `eval_js`, and `downloads_list` pass their rows of G1. |
| M-B | dev | UC8, UC10, UC11, UC19, UC26 | `network_read`, `record_gif`, `clipboard`, and the chords pass their rows. T22 passes in full. G1 and G2 pass. |
| M-C | dev, then prod | UC20 to UC25 | G3 (the earlier targets), T23R (the rerun of T23), SIZE, IMG, and the smoke run P on the real profile pass. The M3 findings for M4 are closed. The docs are true. |

The milestones run one after the other. M-C needs M3 complete (D3).

## 4. TBDs

| ID | What | Owner | Close condition |
|---|---|---|---|
| TBD-1 | The M4 scope from the M3 findings, the deferred M2.1 features, and the T23 rerun list. | The intake issue (section 8) | #370 closes, and the intake issue files the new issues through Phase 5.5 (the rule "Corrections re-enter the checks"). |
| TBD-2 | A client that drops or renames a P1 tool name (research Q34). | The intake issue | #353 closes. The budget itself does not wait: D7 sets it from `make toolsize`. |
| TBD-3 | Closed on 2026-11-25. No P1 tool has a value of its own from #365. `form_fill` uses the `act` values, so it takes each #365 value with no change. | None | Closed |

Proposed close of TBD-1 (#402, 2026-12-03; approved by the person on 2026-12-03, filed the same day, section 12): section 4.1 has one proposal for each M3 output, with ten new drafts D1 to D10 in `docs/M4_ISSUE_DRAFTS.md` (after C2; the "D" lane of the intake, not the decisions D1 to D10 of this plan), and section 4.2 has the T23R list. The status stays open until the person approves. Each new draft then goes through Phase 5.5 and a new version of the sign-off page before it starts.

Proposed close of TBD-2 (#402, 2026-12-03; approved by the person on 2026-12-03, so TBD-2 is closed): no issue. No client of M3 drops or renames an LBA tool name, and no P1 name of section 7.1 matches a built-in name of a client (section 4.3). The status stays open until the person approves.

### 4.1 The proposals of #402 (2026-12-03)

One row for each line of parts 1, 2, and 3 of "Scope for M4" of `test/acceptance/M3.md` (`:2367-2412`), for each issue with the label `m3-finding` (14, read on 2026-12-03 with `gh issue list --label m3-finding --state all`), for each of the eight deferred features (`M3.md:2352-2365`), for TBD-2, for each known item of #402, for each input of #370 that M3 weighed with no issue, and for each client limit (`M3.md:2345-2350`). A proposal is an M4 issue (an intake draft of `docs/M4_ISSUE_DRAFTS.md`, written "draft D<n>" here), a later milestone, or no issue. Q1 to Q6 are the questions of section 4.5.

| Item | Source | Evidence | Proposal | Reason |
|---|---|---|---|---|
| `file_upload` | Part 1 (`M3.md:2373`); `m3-finding` #404 | `t23-file`: `missing_action` in `hermes-inkling` and `hermes-sonnet` (`M3.md:573`, `:579`), `user_step` in `claude-inkling` and `claude-sonnet` (`:585`, `:591`) | No issue. T23R: `t23-file`. | #404 is the M4 tool. |
| `clipboard` | Part 1 (`M3.md:2374`); `m3-finding` #416 | `t23-clipboard`: `missing_action` in `hermes-inkling`, `hermes-sonnet`, and `claude-inkling` (`M3.md:575`, `:581`, `:587`), `user_step` in `claude-sonnet` (`:592`) | No issue. T23R: `t23-clipboard`. | #416 (`clipboard` `write`) and #419 (the paste chord) give the path. |
| `screenshot` (`t23-canvas`) | Part 1 (`M3.md:2375`); `m3-finding` #469 | `t23-canvas`: `missing_action` (missing `screenshot`) in each cell (`M3.md:576`, `:582`, `:588`, `:593`) | No issue (Q1). Not in T23R. #469 closed as not planned on 2026-12-03, with the answer of the person. | A setting, not an M4 action (AM14): `screenshot` exists since M2.1 and is off by default (spec 5, rule 6). It stays a recorded limit of the default list, written by #423 in the part T23R of `test/acceptance/M4.md`. Option (a) of #469 (run it with `screenshot` on) changes AM14, so it goes to the person. |
| `downloads_list` | Part 1 (`M3.md:2376`) | `t23-download` passed in `hermes-inkling` and `claude-sonnet`, and read `user_step` in `hermes-sonnet` and `claude-inkling` (`M3.md:580`, `:586`); no run had `missing_action` (G-B records) | No issue. Not in T23R. | Downloads are not a gap (M3 D6). #407 is the M4 tool. |
| The date picker of the harder set (M3 D23) | Part 1 (`M3.md:2376`) | Both date tasks passed in each Sonnet cell, and no date task reads `missing_action` (`M3.md:612`) | No issue as a missing action. | `act` operates both pickers. The fault of the native date input is #466 (D2). |
| #464 the site prompt hides "Always allow" and "Decline" | Part 2 (`M3.md:2380`), proposed M4 | G-C run `20261202T171047Z-hermes-inkling-t8-list-deferred-r1` lost its 900 s to the prompt (#464) | M4 issue: draft D1, filed as #464 (2026-12-03). | Proposed milestone M4. The prompt is the safety surface of each new M4 rule. On `main` the button row already wraps and the window already fits its content (#332), so the G-C cause is not known: draft D1 starts with a cause step on a scratch Chrome and moves the answers out of the scroll. |
| #465 the profile list is empty with no fix text | Part 2 (`M3.md:2381`), proposed M5 | G-C step 7, the bind (#465) | Later milestone: M5. No M4 issue. | A fault of the install on a real Mac, which M5 (packaging) owns. An M4 person builds from source and gives the grant by hand; `docs/DEV_SETUP.md:159` names it. |
| #466 an `act` on a segment of a native date input gives `covered` | Part 2 (`M3.md:2382`), proposed M4 | `20261202T044326Z-claude-inkling-hard-date-native-eager-r1`, 75 calls (`M3.md:612`) | M4 issue: draft D2, filed as #466 (2026-12-03). | Proposed milestone M4. Draft D2 changes the step of the M3 row `B2-date-native` that expects `covered`, with a record line (as AM13). |
| #467 a cancelled call keeps its tab busy | Part 2 (`M3.md:2383`), proposed M4 | The reproduction of #449 (`~/lba-gate-evidence/m3/i449-repro-20261202T005858Z/`): `read_page` took 16,710 ms after one cancelled `wait_for` | M4 issue: draft D3 (Q2), filed as #467 (2026-12-03). | Proposed milestone M4. Draft D3 adds a control `cancel` to the contract of #398 (Q2). The host relays it with no code change. |
| #468 the CAPTCHA check misses a widget that renders after the load | Part 2 (`M3.md:2384`), proposed M4 | `CC6-auto` and `CC6-act` failed once each in two runs of the regression of #458 | M4 issue: draft D4, filed as #468 (2026-12-03). | Proposed milestone M4. G3 runs these rows again. A late widget can show only on the next read, so draft D4 also changes the steps of `CC6-auto` and `CC6-act` and the M2.2 page `captcha-turnstile.html`, and adds a local page with no network (plan D5). |
| #462 a download hold prompts for old downloads of the history | Part 2 (`M3.md:2385`), proposed M4 | `CC3-new-tab` failed with "Request 1 of 5" in the regression of #458 | M4 issue: draft D5, filed as #462 (2026-12-03). | Proposed milestone M4. It starts with a record of the cause on a scratch Chrome. |
| #458 an `act` on a StaticText ref gave `covered` | Part 2 (`M3.md:2386`) | The four `t23-drag-item` failures (`M3.md:571`, `:578`, `:584`, `:590`) | No issue. | Fixed in M3 (PR #460; ruling of the person of 2026-12-02); #458 is closed. |
| #470 `clientrun` gives `model_error` to a lost browser, an unanswered prompt, a hosted 429, and `model_mismatch` to a lookup 404 | Part 2, harness (`M3.md:2390`), proposed M4 | G-C and G-B runs named in #470 | M4 issue: draft D6, filed as #470 (2026-12-03). | Proposed milestone M4. T23R, P, and draft D9 use the same runner. Draft D6 adds a `refusal` source to the M3 Hermes template (`test/acceptance/m3/clients/hermes/client.json`), and a run that waits on a prompt to its time limit becomes void (Q7). |
| #471 the measures miss a frame click report and a retry before the answer | Part 2, harness (`M3.md:2391`), proposed M4 | `t23-frame-click` (UC19) and `retry-buy` r3 (UC16) of G-B | M4 issue: draft D7, filed as #471 (2026-12-03). | Proposed milestone M4. |
| #472 `CC4-redirect` failed once at `scratch start` | Part 2, harness (`M3.md:2392`), proposed M4 | Run `06b-acceptance-m22.log` of the regression of #458 | M4 issue: draft D8, filed as #472 (2026-12-03). | Proposed milestone M4. G3 runs the M2.2 table again. Draft D8 makes no second start after a hand-off line of Chrome, because a second start then opens a window in the Chrome that took it. |
| #476 compare two hosted models on the harder set (UC15 of M3) | `m3-finding` #476 (filed after #370; ruling of the person of 2026-12-03, "Accept, move to M4") | Both hosted cells passed HARD 5 of 5 in G-B (`M3.md` "Harder set"); no run compared two hosted models | M4 issue: draft D9 (Q3), filed as #476 (2026-12-03). | Proposed milestone M4 by the ruling. The second model is the choice of the person (Q3). The run is a new gate step, HOST2, on the remote Mac after G3: 1 served check and 5 tasks in 2 hosted cells. |
| The link URL on `read_page` items | Part 3 (`M3.md:2396`); `M3.md:2358` | `t8-links` passed 11 of 12 runs of G-A and 4 of 4 of G-C; no run failed for want of a URL | No issue. | Do not build (#370). |
| An echo of the target in the `act` result | Part 3 (`M3.md:2397`); `M3.md:2359` | No run shows an `act` on a wrong item that the model did not notice | No issue. | No evidence. |
| A snapshot diff | Part 3 (`M3.md:2398`); `M3.md:2360` | 271 `act` results with `page_changed: true`: median 463 to 847 bytes, largest 1,493 bytes | No issue. | Do not build: the results are small. |
| A page-level wait for a network idle | Part 3 (`M3.md:2399`); `M3.md:2361` | 2 `miss_late` of 228 measured acts; no task failed for a wait | No issue. | No evidence. |
| `wait_for` until a text is gone or an element is hidden | Part 3 (`M3.md:2400`); `M3.md:2362` | No task asks for it, and no run failed for want of it | No issue. | No evidence. |
| A screenshot of a region, or a zoom | Part 3 (`M3.md:2401`); `M3.md:2363` | No grid run had `screenshot` on | No issue. | No evidence. |
| A hash of role, name, and value for the quiet wait | Part 3 (`M3.md:2402`); `M3.md:2364` | 32 `miss_during` of 207 measured acts on HARD: changes with the same node count inside the act | M4 issue: draft D10 (new issue), filed as #521 (2026-12-03). | Build (#370). A longer quiet period cannot see these changes (decision `quiet_period_ms` of #365). 12 of the 32 misses are a change of a state (`disabled`), so the hash takes role, name, value, and each state but the focus. A change of the hash alone gives `page_changed: true` and keeps the generation (a dated change of spec 17.3), and it changes three M3 rows of `b2.json`, with record lines. |
| The form helpers, with `form_fill` | Part 3 (`M3.md:2403`); `M3.md:2365` | `t8-form` passed 12 of 12 runs of G-A | No new issue: #403 builds `form_fill`. | Already in M4. |
| The part of `form_fill` that #403 leaves out: `<select multiple>`, and date, time, and color inputs (M2.1 review F14 (e)) | Part 3 (`M3.md:2403`); `docs/M4_ISSUE_DRAFTS.md`, A6, Out | No M3 task has a multiple select or a color input in a form; the native date task passed in both Sonnet cells through `act` | No issue (Q6). | No evidence of a need. Draft D2 makes the `act` path of a date field work and names it in the fix of `type`. |
| TBD-2: a client that drops or renames a P1 tool name | `M3.md`, "Tool names and tool size" (`:894`) | Section 4.3 | No issue. | No drop, no rename, no name match. |
| Known item 1: the M3 row `B1-clipboard` expects `bad_args` for `Meta+v` | #402; AM13 | `test/acceptance/m3/rows/b1.json:42`, step `paste_chord` (`:53`) | No issue. | #419 changes the row with a record line (AM13). |
| Known item 2: `make m3-base` pins the 13 and 14 tool names of M2.2 | #402; AM13 | `offTools` (`test/gate/m3base/main.go:52-53`); `toolsOff` and `toolsOn` (`:285-294`) | No issue (Q5). #424 records it (its edit of 2026-12-03). | G3 does not run it (AM13). On the M4 code its lines `tools-off` and `tools-on` read `FAIL`, because the default list has 17 tools. The proposal: #424 records it as a record of M3 that is not kept runnable on the M4 code, as plan A1 of M2.2 did for `make investigate`. |
| Known item 3: `clientrun` must read `test/acceptance/m4/t23r.json` (AM14) | #402; #397 | No flag for a task file (`test/gate/clientrun/main.go:35-37`); `clientrun grid --test T23` reads `tasks/t23.json` beside the `--cells` table (`testTasks`, `test/gate/clientrun/tables.go:1108`); the staged dry run of #397 exits 0 (`docs/M4_ISSUE_DRAFTS.md`, "The staged dry run of the D40 row") | No issue. Owner: #423. | #423 copies `t23r.json` to `tasks/t23.json` of its staged folder (AM26, AM54), so the runner needs no change for it. |
| The five weak task checks of #358 | Weighed by #370 (`M3.md:2407`) | No run of record of G-B passed by the weak path | No issue. | As #370. |
| The T9 check by the counter signature of the daemon (#356) | Weighed by #370 (`M3.md:2408`) | Each T9 row of G-A reads as the daemon counts | No issue. | As #370. |
| Late page timers in a background agent tab (#359) | Weighed by #370 (`M3.md:2409`) | No task failed for it | No issue. | As #370. |
| `gaterun` cannot check `page.cover` in `expect` (#359) | Weighed by #370 (`M3.md:2410`) | No failed row | No issue. | A limit of the harness (#370). |
| `act` `scroll` with a `ref` and `dy` together, and `find` on the stored tree only (#359) | Weighed by #370 (`M3.md:2411`) | No task failed for either | No issue. | As #370. |
| The `user_step` rows of `t23-download` | Weighed by #370 (`M3.md:2412`) | The click result had `"download":"allowed"`, and the model waited for the user, as the prompt of the task invites | No issue. Not in T23R. | A step for the user. A new wording of the task would make it another task than the one of M3, and the pass condition of D40 does not apply to it. |
| Hermes: the MCP circuit breaker answers for about 60 s after 3 error results in a row | Client limits (`M3.md:2349`) | The 4 Hermes rows of T9 in G-A | No issue. | A limit of the client: LBA has no client-specific code (spec section 13, item 3). A Hermes run of T23R or of draft D9 with 3 errors in a row can lose up to 60 s. |
| Hermes: the bridge `tool_call` drops `args` with no named key | Client limits (`M3.md:2350`) | 8 runs (`t8-links`, `t23-keys-chord`, `t23-frame-click`, `hard-list-scroll`, `hard-modal`, `t25-actor`, `retry-buy`, `t8-list`), each with the model error as its cause | No issue. | A limit of the client, as above. |

### 4.2 The T23R list (#402, 2026-12-03)

The source: the 92 runs of record of the T23 grid of G-B (`~/lba-gate-evidence/m3/g-b-20261202T0251Z/m3/grid-20261202T025539Z-T23.json`; the record of each run read on 2026-12-03 with the `jq` command of #423). 9 runs have the cause `missing_action`: `t23-file` in 2 cells, `t23-clipboard` in 3, and `t23-canvas` in 4. The grids HARD, T25, and RETRY of G-B and the grids T8 and T9 of G-A have none.

| Task | Category | M3 record of record | M4 tool that gives the path | Cells of T23R | `needs` in the copy | `answers` (added) |
|---|---|---|---|---|---|---|
| `t23-file` | `files` | `missing_action` in `hermes-inkling` and `hermes-sonnet`; `user_step` in `claude-inkling` and `claude-sonnet` | `file_upload` (#404) | `hermes-inkling`, `hermes-sonnet`, `claude-inkling`, `claude-sonnet` | No change: `["tab_open", "read_page", "act:click", "file_upload"]` already names the tool. | `[{"prompt": "protected", "click": "Allow"}]`: each `file_upload` asks with the rule `file_upload` (Q5, D25). |
| `t23-clipboard` | `clipboard` | `missing_action` in `hermes-inkling`, `hermes-sonnet`, and `claude-inkling`; `user_step` in `claude-sonnet` | `clipboard` `write` (#416), then the paste chord, `act` `key` `v` with `Meta` (#419) | the same four | Change: `["tab_open", "read_page", "clipboard", "act:key"]`. The check wants a trusted `paste` event (`trusted=true`), which only the chord gives. | `[{"prompt": "protected", "click": "Allow", "times": 2}]`: the paste chord asks with `clipboard_read` (Q7, D34), and a `clipboard` `read` of the model asks too (Q6, D32). |

Not in T23R, each with its row in section 4.1: `t23-canvas` (a setting, AM14, Q1), and `t23-download` (no `missing_action`, M3 D6). No T23 task of M3 needs a chord of `Meta` with `c`, `x`, or `v`, so no chord task had `missing_action`; the chord comes in through `t23-clipboard`. The run: 2 tasks in 4 cells, 8 runs, 4 of them in the hosted cells. A run of a Claude Code cell that hands the step to the user again reads `user_step` (accepted by the person for M3 on 2026-12-02), which is not `missing_action`, so it does not fail D40.

### 4.3 TBD-2: the tool names (#402, 2026-12-03)

- `test/acceptance/M3.md`, "Tool names and tool size", the table (`:1134-1143`): six rows (`hermes-inkling` and `hermes-sonnet` in the modes `deferred` and `eager`, `claude-inkling` and `claude-sonnet` in the mode `eager`), each with 0 dropped, 0 bare name match, and 0 sent name match. Each eager list is under 3,000 tokens (1,959 for Hermes, 1,847 for Claude Code).
- Each client sends each LBA name as `mcp__lba__<name>` (H5, K2), for each name alike. That is the MCP form of the client, not a rename by LBA.
- The P1 names of section 7.1 did not exist in M3, so no M3 run sent them. A check of 2026-12-03 (#402): no P1 name is a quoted name in `toolsets.py` of Hermes at `ae2a81c`, and none is one of the 22 built-in names of Claude Code 2.1.333 in `m3/toolsize/names/claude.builtins` of `~/lba-gate-evidence/m3/r4-20261201T231427Z/`. No built-in name starts with `mcp__`, so no sent name can match.
- In the mode `deferred` of Hermes the catalog names each LBA tool in the form `full`: 1,064 characters for the header and 13 lines in the capture of R4 (`hermes-inkling-deferred.json`), under a budget of 4,000 tokens (`M3.md`, "The code-read parts"). Eight more lines keep the form `full` (projected, not measured).
- So TBD-2 closes with no issue. Step SIZE (plan D7) measures the lists of LBA.

### 4.4 The new use cases (proposed, #402, 2026-12-03)

UC30 is closed (section 2.7), so the new IDs start at UC31. Each has the tag `in` after the approval of the person. None has `smoke`.

| ID | Use case | Draft |
|---|---|---|
| UC31 | As the person, each answer of a prompt is in view with no scroll at the default window size, so that I can always see and press Decline. | D1 (#464) |
| UC32 | As a model, an `act` `click` on a part of a native date or time input reaches the field, and `act` `type` on such a field gets a fix that names the path that works. | D2 (#466) |
| UC33 | As the person and as a model, a call that the client cancels ends in the extension at once, so that the next call on the tab does not wait. | D3 (#467) |
| UC34 | As the user, a challenge widget that renders after the load gets `captcha_detected` on the next call that reads the page, so that the model hands over and does not act on it. | D4 (#468) |
| UC35 | As the user, a download hold asks only for a new download of an agent tab, never for an old item of the download history. | D5 (#462) |
| UC36 | As the author, a run that LBA, Chrome, a prompt, or the endpoint could not serve is void or has its own cause, and is never `model_error`, so that a model rate counts only the model. | D6 (#470) |
| UC37 | As the author, the measures count a frame click with the report of the frame that took it, and give a retry before the answer of the person its own class, so that a value decision reads no false miss. | D7 (#471) |
| UC38 | As the author, a scratch Chrome that exits at its start gets one more try, or a record of its exit status and the last lines of its log, so that a flaky start is told apart from a hand-off to the Chrome of the person. | D8 (#472) |
| UC39 | As the author, the harder set runs in a cell with a second hosted model beside a Sonnet 5.5 cell, so that the record says whether the tasks separate two hosted models (UC15 of M3). | D9 (#476) |
| UC40 | As a model, `page_changed` is true after an `act` that changes the role, name, value, or a state (other than the focus) of a node while the node count stays the same, so that I read the new state. | D10 (#521) |

### 4.5 The questions for the person (#402, 2026-12-03)

The answer of the person (2026-12-03, https://github.com/cleotev/browser_agent/issues/402#issuecomment-7392879356): "Q1-Q7: accept all proposals." So each proposal below stands as written, and the filing of Q4 is approved. Section 12 has the filed state.

- Q1 (#469, AM14): `t23-canvas`. (a) T23R also runs `t23-canvas` with `screenshot` on (a staged client entry with `--screenshots`), which changes AM14; or (b) the canvas category stays a recorded limit of the default list. The proposal: (b).
- Q2 (#467, plan D6): draft D3 adds the control `cancel` to the M4 contract after #398 merges, and `protocol_version` stays 4, because `m4` ships both sides as one unit and no released version 4 exists before the merge of `m4`. Approve D3 in M4 on these terms, or move #467 to M5. The proposal: M4.
- Q3 (#476): the second hosted model of draft D9 and its client. The proposal: the client of `hermes-sonnet` (Hermes with the hosted provider of M3), so the model is the only difference; the person names the model and its provider id, and the cost is 1 served check and 5 tasks in 2 hosted cells (11 hosted runs, plus void tries).
- Q4 (filing): each intake draft of a finding (D1 to D9) is filed as an edit of its finding issue (title, body, and the board P14), with the first body kept as a comment, as M3 did with #458 and #462; draft D10 is a new issue. Or each draft is a new issue that closes its finding. The proposal: the edit.
- Q5 (known item 2): `make m3-base`. (a) #424 records it as a record of M3, not kept runnable on the M4 code; or (b) an M4 issue changes its pins to the M4 lists. The proposal: (a).
- Q6 (the part of `form_fill` that #403 leaves out): no M4 issue for `<select multiple>`, date, time, and color fields; or a new draft after #403 and draft D2 that gives `form_fill` date and time fields. The proposal: no issue.
- Q7 (#423, AM14): drafts D2, D6, and D10 change files under `test/acceptance/m3/` (the M3 rows `B2-date-native`, `B2-list`, `B2-list-pick`, and `B2-date-grid`, and the Hermes template), each with a record line, as #419 does for `B1-clipboard` (AM13). #423 has the criterion "`git diff --stat main -- test/acceptance/m3` is empty", which then cannot hold. After draft D6 a T23R run that waits on a prompt to its time limit is void and has no run of record, so the check of D40, which reads only runs of record, would not see it. The proposal: after the approval, the orchestrator changes two criteria of #423: the diff check reads only the changes of #423 itself, and the T23R part also checks that each planned run has a run of record (as condition 3 of G-B). The new gate step HOST2 of draft D9 also needs a row in section 9.3 and a part in the records of #424.

## 5. Research (2026-11-25)

`docs/M4_RESEARCH_NOTES.md` has the research: seven lenses and one synthesis, with 165 findings, the contradictions C1 to C11, and the questions Q1 to Q35. No lens started Chrome. The decisions of section 6 answer each design question. The investigation (D4) answers each live question (Q1 to Q10) on a scratch Chrome.

The facts that decide the most (each from the notes, with its source there):
1. `Runtime.evaluate` needs no `Runtime.enable` (V8 source, chrome-apis 3). The 18.1 rows of `eval_js` and `clipboard` say "Yes, for the call only" (C1).
2. `Runtime.enable` sends again the console messages and the exceptions that came before it, 1,000 at most, until a navigation (chrome-apis 4). So `console_read` can turn `Runtime` on and off inside one call.
3. `Network` sees no request from before `Network.enable`, and `Network.disable` clears what it kept (chrome-apis 7, C2).
4. `DOM.setFileInputFiles` works through `chrome.debugger` only with file access, which an unpacked extension has by default (chrome-apis 10). Chrome checks no folder, so the daemon owns the path check.
5. A paste chord reads the system clipboard with no prompt from Chrome (chrome-apis 18, C6). A clipboard read through `navigator.clipboard` has a second check on the browser side, which focus emulation does not reach (chrome-apis 17, C7).
6. `chrome.downloads` has no tab field, and a decline erases the item (chrome-apis 14, C8).
7. The tool list is 1,822 tokens with screenshots off and 1,926 with them on. Seven P1 tools project to about 2,906 tokens, and eight to about 3,046 (config-policy, not measured; C10).
8. `test/acceptance/m22/rows/cc5.json:55` expects `bad_args` for the copy chord after a `type_secret` (C5). M4 changes it to `secret_visible`.
9. M3 has barely started: `origin/m3` is `main` plus the M3 plan files, and only #347 has code (m3-handoff).

Base check of 2026-12-03 (#397): the correction list is in `docs/M4_ISSUE_DRAFTS.md`, section Base check (A0).

## 6. Phase 2 decisions (2026-11-25)

Each row is the choice of the planner, under the authority of 2026-11-25. "INV" marks a default that the investigation (D4) confirms on a scratch Chrome. If a row fails there, the investigation files a defect with the facts, and the fallback of the row applies. Only D33 has a stop rule.

### 6.1 Process

| ID | Decision | Text |
|---|---|---|
| D1 | Branch | All M4 work goes on the branch `m4`. The plan files are its first commit. `/project-orc 14 --merge-rollup` starts with the base-branch override `browser_agent=m4`. The merge of `m4` into `main` stays with the person. |
| D2 | Test levels | Spec 10.1 applies. A use case gets one unit test in each layer that holds its logic, and one gate row. No new test goes through `test/fakeext` or `test/fakechrome`, and harness code gets no test, except the one runner test. An issue that needs another test gives the reason. Work on an issue uses `make test-fast`. `make test` runs one time before a merge. |
| D3 | M3 first | M4 and M3 change the same files (research, the overlap list: `act.ts`, `grants.ts`, `input.ts`, `quiet.ts`, `waitFor.ts`, the gaterun files, the Makefile, `cmd/lba/build_test.go`, and the spec). So `m4` is cut from `main` after `m3` merges into `main`, and no M4 issue starts before that. The plan can be filed now. Reason: two milestones on one set of files give merge conflicts in each wave, and M-C needs the M3 runner and the M3 findings. |
| D4 | Investigation first | One investigation issue (gate step INV) runs the rows J1 to J10 on a scratch Chrome right after the test bed: the replay of `Runtime.enable` (Q1), `navigator.clipboard` under focus emulation (Q2), the chords and the pasteboard (Q3), an off command after the time limit (Q4), `Network` and `Runtime` in a frame session (Q5), the headers that `Network` shows (Q6), `DOM.setFileInputFiles` with the gate extension (Q7), `Page.captureScreenshot` on a background tab (Q8), `Page.setInterceptFileChooserDialog` (Q10), and `Runtime.evaluate` with no `enable` (C1). It blocks only the issues that depend on a row. |
| D5 | Gate runs | As in M2.2: a gate subagent runs each row on a scratch Chrome beside the real Chrome, and a second subagent reads the images and the GIF frames (step IMG). The gate Chrome is 158. No M4 row leaves the computer. |
| D6 | Contract | The contract issue writes spec section 17.5, "M4 contract", from this plan, with the schema, both codecs, and the fixtures. `protocol_version` goes from 3 to 4, because an older daemon refuses an unknown prompt rule (`Grant.Valid`, `internal/proto/envelope.go:284-293`). |
| D7 | Tool list budget | R5 holds for each list that a config can give: the default list, the list with each key of D8 on, and each list between them. The count is the one of `make toolsize`: bytes divided by 4, rounded up, and 3,000 exactly is over. The contract issue adds the P1 schemas to `test/investigate/drafts.json` first, so that `make toolsize` projects each list before the code. A projection over the budget is a defect of the contract issue: the descriptions get shorter, and no tool goes. |
| D8 | Default tools | On by default: `form_fill`, `file_upload`, `downloads_list`, and `clipboard`, because a person uses these actions (T23 categories). Behind the config key `dev_tools = true` and the flag `lba mcp --dev-tools`, off by default: `console_read`, `network_read`, and `record_gif`, because they are tools for a developer, and a small model gets a shorter list. Behind the config key `eval_js = true`, with no flag, off by default: `eval_js` (D17). A tool that is off is not in the tool list, as `screenshot` (spec 5, rule 6). |
| D9 | Earlier gates | They stay runnable. G3 runs the M1, M2.1, and M2.2 targets on the M4 code, with the `seed` step. The row `cc5.json:55` changes from `bad_args` to `secret_visible` in the chord issue, with a record line (C5). |
| D10 | Gate table | The M4 rows go in `test/acceptance/m4/rows/`, with one JSON file for each issue that adds rows. `gaterun` gets the flag `--record <name>` for the name of its record files (now fixed to `M2.2.md` and `m22/`, `test/gate/gaterun/evidence.go:24`, `engine.go:255`). The targets are `make investigate-m4`, `make acceptance-m4`, and `make acceptance-m4-lifecycle`. `test/acceptance/M4.md` is the record form. |
| D11 | Test pages | New pages go in `test/pages/m4/`, with no test of their own. The test server gets a multipart route that logs the name, the size, and the SHA-256 of each file it gets, and a route that needs an `Authorization` header and sets a cookie. |

### 6.2 Rules for each P1 tool

| ID | Decision | Text |
|---|---|---|
| D12 | Site permission | `file_upload`, `console_read`, `network_read`, `eval_js`, `clipboard`, and `record_gif` with `op: start` check the top site of the tab (`TOP_TOOLS`, `extension/src/checks/site.ts:22`). `form_fill` sends only `act` requests (D16), which `TOP_TOOLS` already holds, so the extension gets no `form_fill` request. `downloads_list` and `record_gif` with `op: stop` are not gated, as `tab_list`. `file_upload`, `eval_js`, and `clipboard` refuse a tab in state `user` with `user_has_control` (`STATE_TOOLS`, `checks/state.ts:11`). The reads `console_read` and `network_read` work in state `user`, as `read_page`. The issue of each tool adds its name to each list of the research (MT15: `site.ts:22`, `state.ts:11`, `pipeline.ts:62-65`, `dispatch.ts:50`, `:55`, `:529`, `:544`) where its row of this table puts it. |
| D13 | Page content | Each P1 string that comes from a page goes in a new key of the `page` block: `console`, `requests`, `script`, `clipboard`, and `downloads`. So the daemon walk (`internal/daemon/result.go:415`) masks each sent secret with `***` (ruling R7, rule 2) and the detector scans it (D67 of M2.2), with no second mechanism (Q26). |
| D14 | CDP | Each P1 tool sends only the commands of its row in section 18.1, and the contract issue writes each row from D15 to D35. A domain that a call turns on, it turns off before its response. The safety net for the time limit is the raw path of focus emulation (`onEnd`, `extension/src/cdp.ts:146-152`, and `focusOff`, `:333-343`): the off command goes out after the response. It is not on the `cdp` list of the call (`listFor`, `:154-156`, C3), and the extension unit test proves it. This answers spec :683. `checkCDP` (`test/gate/gaterun/checks.go:24`) gets an allow list for each tool: `Runtime.enable`, `Runtime.disable`, `Log.enable`, and `Log.disable` for `console_read`, and `Network.enable` for `network_read` (D19). |
| D15 | Audit | Each new field kind is masked by default (the allow list of `internal/daemon/auditmask.go:95-136`). Logged: `ref`, `op`, `level`, `max`, the key names of the secret fields of `form_fill` (the audit kind of D55 of M2.2), and the `path` of `file_upload`, so that the person sees which file went out. Masked: each `value` of `form_fill`, the `text` of `clipboard`, and the `script` of `eval_js`. |

### 6.3 `form_fill`

| ID | Decision | Text |
|---|---|---|
| D16 | Shape | Input: `tab_id`, `fields` (1 to 20 items, each `ref` and exactly one of `value`, `option`, or `secret`). `value` is text for a text field, `option` is the label or the value of a `<select>` option, and `secret` is a key name of the secrets file. The model knows the kind from the role of `read_page`, and the daemon needs no read of the page. A checkbox or a radio is not a `form_fill` field: the model uses `act` `click`. Output: the `act` result, plus `fields`, a list of `ref`, `ok`, and `error` (code and message) for each field. The daemon runs each field as one `act` request (`type`, `select`, or `type_secret` with its two steps, `internal/daemon/tool_secret.go:79-112`), so the grant hash of a secret field is the fixed hash of `type_secret` (`hashInput`, `extension/src/prompts.ts:152`) and holds no value. So each check of `act` holds for each field, and the CDP row is "the commands of `act`, once for each field" (spec 18.1). A text field ends with only its value: the field is emptied first. The issue reads `act` `type` and uses a select-all command before the text if `type` does not replace. A field that fails gets its error, and the next field runs. Two cases stop the call and give `not_run` to each field after: an error that ends a call (`no_browser`, `user_has_control`, `site_not_allowed`, `protected_action_declined`, `dialog_open`), and a field after which the generation went up, because its refs are old. A `value` on a password field gets `use_type_secret` for that field. `form_fill` never presses Enter and never submits. |

### 6.4 `eval_js`

| ID | Decision | Text |
|---|---|---|
| D17 | Two switches | (1) The config key `eval_js = true` puts the tool in the list. It has no flag, as `launch` (a flag in the MCP entry of a client is a choice of the client, not of the person). (2) The extension runs a call only when the person turned on "Page scripts" in the side panel. The switch is in `chrome.storage.session`, so it ends when Chrome quits, and the kill switch and Stop turn it off. Else the call returns the new code `script_off` with the source `user`. So T15 holds in two layers (C4, C11). Reason: a key in a file that the client can move (`LBA_HOME`, `internal/paths/paths.go:68-83`) is not a word of the person, and the extension is the one owner of permissions (spec section 4.1, item 4). |
| D18 | Run | Input: `tab_id`, `script` (1 to 10,000 characters), `frame?` (no frame: the top document). `Runtime.evaluate` with `returnByValue: true`, `awaitPromise: true`, `userGesture: false`, and `timeout` 10,000 ms, and no `Runtime.enable` (INV, C1; fallback: `Runtime.enable` and `disable` inside the call, as the present row). Output: `page.script` with the value as JSON text, 20,000 characters at most, or the exception text. The detector and the mask run on it (D13). |

### 6.5 `console_read` and `network_read`

| ID | Decision | Text |
|---|---|---|
| D19 | `console_read` | Input: `tab_id`, `level?` (`error`, `warning`, or `all`; default `all`), `max?` (1 to 100, default 20). In each session of the tab (the top session and each frame session), the call sends `Runtime.enable`, takes the replay (`consoleAPICalled`, `exceptionThrown`), sends `Runtime.disable`, and the same for `Log`. Output: `page.console`, a list of `level`, `source` (`console`, `exception`, `network`, `other`), `text` (500 characters at most), and `url?`, newest last, with `dropped` (the count over `max`). INV J1 proves the replay. Fallback: the call reads only the messages of the call time and says so in its description. |
| D20 | `network_read` | The DevTools pattern. The first call on a tab sends `Network.enable` in each session of the tab and returns `listening: true` and no requests. The tool description says: "The first call starts the list. Load the page again or act, then call again." `Network` stays on for that tab until the debugger detaches, the tab closes, Stop, the kill switch, or `client_gone`. The 18.1 row says so, as for `Page`. The extension keeps the last 200 requests of the tab in memory: `id`, `method`, `url`, `status`, `type`, and the request and response headers. It writes `***` for the value of `Authorization`, `Proxy-Authorization`, `Cookie`, and `Set-Cookie` in each of the four places (C2, Q27) before it keeps a header, so no store holds the value. Input: `tab_id`, `id?`, `max?` (1 to 100, default 20). With no `id`: `page.requests`, a list of `id`, `method`, `url`, `status`, `type`. With an `id`: the headers of that request. No body (deferred, section 2.7). A worker restart loses the list. The next call then starts again and says `listening: true`. |

### 6.6 `file_upload`

| ID | Decision | Text |
|---|---|---|
| D21 | Shape | Input: `tab_id`, `ref`, `path` (an absolute path, or a path that starts with `~/`, expanded from `paths.Home`, never `$HOME`). Output: the `act` result, with `file` (`name`, `size`). |
| D22 | `path_blocked` | The daemon owns the check, because Chrome checks no folder (chrome-apis 10). It cleans the path, checks it, resolves each symbolic link, and checks the result again, with no case (APFS has no case by default). Refused folders: `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.config/lba` and the config folder of LBA, `~/Library/Keychains`, the state folder of LBA (the audit log), and the Chrome data folder `~/Library/Application Support/Google/Chrome`. Refused files: the `secrets_file` and `accounts.md`. The check runs on the text of the path first, so a refused path that does not exist is refused too. A path that is not a regular file gets `bad_args`. The code `path_blocked` (`internal/proto/envelope.go:147`) has the source `builtin`, the message "LBA does not upload files from this folder.", and the fix "Choose a file outside the folders of keys, passwords, and LBA." Recorded limits: a hard link, and a change of the file between the check and the read of Chrome. A client with a shell can read these files with no LBA, so these limits give a page no new path. |
| D23 | Target | The `ref` can be an `<input type="file">` or a control that opens a file chooser (a label or a button, because many sites hide the input). For an input, the extension sends `DOM.setFileInputFiles` with its `backendNodeId`. For another control, it sends `Page.setInterceptFileChooserDialog` on, clicks the control through the `act` click path with each check, takes the `backendNodeId` from `Page.fileChooserOpened` in 2 seconds, sends `DOM.setFileInputFiles`, and sends the intercept off before its response. INV J9. Fallback: only an input ref works, and another ref gets `bad_args` with the fix "Use read_page with filter all to find the file input." The chooser of macOS never opens, because the intercept holds it (Q9). |
| D24 | Site | Before the send, the extension checks the site permission of the top site and of the frame of the target (as `act`). |
| D25 | Prompt | Each `file_upload` asks first: a protected prompt with the new rule `file_upload`. The text: "<client> wants to upload <file> to <site>." with the full path and the size, and the reason "The file leaves this computer." An allow is a once grant (D11 of M2.2). There is no allow folder, because the config has no list type (`internal/config/config.go:41-42`) and a prompt for each file is the word of the person for that file (UC29, Q22). A decline returns `protected_action_declined` with the source `builtin` and keeps no declined target. |

### 6.7 `record_gif`

| ID | Decision | Text |
|---|---|---|
| D26 | Steps, not a clock | Input: `tab_id`, `op` (`start` or `stop`). `start` takes one frame. While the recording is on, each call on that tab takes one frame at its end, after its quiet wait. So each CDP command stays inside a call, and the GIF shows each step of the task. `stop` takes the last frame and returns `path`, `frames`, and `skipped`. The frame is `Page.captureScreenshot` (JPEG, quality 60, 800 pixels wide at most), as `screenshot`. 200 frames at most: at the cap the recording keeps the first 199 and the last. Reason: a capture loop sends commands outside a call, and a hidden tab can give no new frames (chrome-apis 12). |
| D27 | File | The extension sends the frames with the `stop` response (Chrome to host holds 64 MiB). The daemon encodes the GIF with `image/gif` of the Go standard library (no new entry in `NOTICE`), with 1 second for each frame and one play. It writes `<state folder>/recordings/<UTC time>-tab<id>.gif`. It makes the folder with mode 0700 (`internal/paths/dir.go:16-42`) and the file with mode 0600, as the audit log. The daemon removes no file. |
| D28 | Secrets and ends | A frame is not taken while `screenshot` would return `secret_visible` (`checkShot`, `extension/src/secrets.ts:140-144`). It counts in `skipped`. Stop, the kill switch, a tab close, `client_gone`, and a worker restart discard the recording with no file. A `stop` then returns the new code `not_recording` with the fix "Call record_gif with op start." |

### 6.8 `downloads_list`

| ID | Decision | Text |
|---|---|---|
| D29 | Store | A new store `download_log` in `chrome.storage.session`, for each client: the downloads that the source signals of M2.2 (D37, A20, R16) tied to an agent tab of that client. Each entry: `id`, `name` (the file name), `path` (the full path, when Chrome gave one), `url`, `state` (`held`, `in_progress`, `complete`, `interrupted`, or `declined`). The extension writes the entry when the hold starts, and changes it on an answer and on `chrome.downloads.onChanged`. A decline writes `declined` before the cancel and the erase (C8). 50 entries at most for each client, oldest out. `client_gone` removes the entries of that client. |
| D30 | Shape | Input: `max?` (1 to 50, default 10). Output: `page.downloads`, newest first. A download of the person, or of another client, is never in the list (UC27). The tool sends no CDP command (the 18.1 row). |

### 6.9 `clipboard` and the chords

| ID | Decision | Text |
|---|---|---|
| D31 | `write` | Input: `tab_id`, `op` (`read` or `write`), `text?` (`write` only, 1 to 10,000 characters). `write` runs `navigator.clipboard.writeText` through `Runtime.evaluate` with `userGesture: true` and `awaitPromise: true`, inside focus emulation, with no `Runtime.enable` (INV J2). No prompt (spec 16). |
| D32 | `read` | `read` asks first: a protected prompt with the new rule `clipboard_read`. The text: "<client> wants to read the clipboard on <site>." and the reason "The clipboard can hold data from outside the browser." The prompt does not show the clipboard. An allow is a once grant. Then `navigator.clipboard.readText` as for `write`. Output: `page.clipboard`, 20,000 characters at most. A decline returns `protected_action_declined` with the source `builtin`. |
| D33 | Stop rule | INV J2 tests `read` in a background agent window. **Stop rule:** if Chrome refuses the read or shows its own prompt (C7), the investigation halts and the orchestrator asks the person. Only the clipboard issue waits. Reason: the fallbacks (the permissions `clipboardRead` and `offscreen`) change the permission list of R8 and T17, and only the person can change R8. |
| D34 | Chords | The three rows `Meta+KeyC`, `Meta+KeyX`, and `Meta+KeyV` go into `MAC_COMMANDS` (`extension/src/keys.ts:93-97`), and the daemon refusal `clipboardChord` goes (`internal/daemon/variants.go:76`, `:232`). The paste chord reads the system clipboard (C6), so it asks with the rule `clipboard_read`, as `clipboard` `read`. The copy chord and the cut chord return `secret_visible` when the target is a masked node: the `ref`, else the focused node (the focused node read of D34 of M2.2), or each textbox of a tab after a history move (ruling R7, rule 4). The fix: "Do not copy a secret. Use act with action type_secret to enter it." The new rule `clipboard_read` and the new codes come with the contract (D6). |
| D35 | Pasteboard in the gate | A scratch Chrome and the person share the system pasteboard (Q3). Each clipboard row saves the pasteboard with `pbpaste` in a `cmd` step first, uses a fixed test text, and puts the saved text back with `pbcopy` at its end, also when the row fails. A clipboard row that is not text is a recorded limit. |

### 6.10 Whole milestone

| ID | Decision | Text |
|---|---|---|
| D36 | New codes | `script_off` (D17), `not_recording` (D28), and `clipboard_denied` (Chrome refused a read or a write; the fix names `hand_over`). `path_blocked` gets its texts (D22). The 17.5 error table has each text. |
| D37 | Prompt rules | Two new rules of the kind `protected`: `file_upload` and `clipboard_read`, in the five places that tests pin to each other (research, ui-prompts: `extension/src/proto.ts:103-119`, `internal/proto/envelope.go:84-106`, the schema `:241-245`, `prompt_kinds_view.ts:65-72`, and the fixtures). No new prompt kind. |
| D38 | Stop and the kill switch | Stop and the kill switch turn `Network` off on each listening tab, discard each recording, and turn "Page scripts" off (`stopStep`, `extension/src/stop.ts:55-65`). A worker restart loses the listeners and the recordings, as for the downloads signals (M2.2, Recorded limits, item 8). |
| D39 | T22 | Each part of T22 is a gaterun row in `test/acceptance/m4/rows/t22.json`. The parts that exist only as M1 or M2.1 scripts get new rows: the confirm and prompt dialogs, a type in a frame from another site, the new-target link, the popup, `not_attachable` on `chrome://`, and the drag (research, gate-harness). "A popup that calls `window.opener` after a round trip" means: the popup gets a response from the test server, then calls `window.opener.postMessage`, and the first tab shows the message (Q31). |
| D40 | T23 rerun | Gate step T23R runs again, through the M3 runner `clientrun`, each T23 task whose M3 record of record has the cause `missing_action`, on the M4 code, in the four cells. The pass condition: no run of these tasks has the cause `missing_action`. The task files get `answers` for the new rules (the answer watcher of #360). The intake issue (TBD-1) gives the final task list. The list (#402, 2026-12-03, section 4.2; approved by the person on 2026-12-03): `t23-file` and `t23-clipboard`, in the cells `hermes-inkling`, `hermes-sonnet`, `claude-inkling`, and `claude-sonnet`; `t23-canvas` and `t23-download` are not in it. |
| D41 | Smoke P | Gate step P: a subagent runs the `smoke` use cases (UC1, UC3, UC4, UC8, UC9) on the local test pages in the real Chrome profile, with `dev_tools` on. The person answers a site prompt only when the real profile has no saved answer for the test host. The run writes no file outside the state folder of LBA. |
| D42 | PSL | The public suffix list snapshot is new in the docs issue (ruling R18). |

## 7. Phase 3: the contract (2026-11-25)

M4 changes the shared schema (`schema/messages.schema.json`), so the first issue of the board is the contract issue (D6). It writes spec section 17.5, "M4 contract", from this section. Each other issue has "Blocked by" the contract issue.

### 7.1 New shapes (`protocol_version` 4)

**MCP tools** (the daemon declares each one in `toolTable`, `internal/daemon/tools.go`):

| Tool | Input | Output (after the header) | Default |
|---|---|---|---|
| `form_fill` | `tab_id`, `fields` (1 to 20 of `{ref, value}`, `{ref, option}`, or `{ref, secret}`) | the `act` result, `fields` (`ref`, `ok`, `error?`) | on |
| `file_upload` | `tab_id`, `ref`, `path` | the `act` result, `file` (`name`, `size`) | on |
| `downloads_list` | `max?` (1 to 50, default 10) | `page.downloads` (`id`, `name`, `path?`, `url`, `state`) | on |
| `clipboard` | `tab_id`, `op` (`read`, `write`), `text?` | `ok`; for `read`, `page.clipboard` | on |
| `console_read` | `tab_id`, `level?` (`error`, `warning`, `all`), `max?` (1 to 100, default 20) | `page.console` (`level`, `source`, `text`, `url?`), `dropped` | `dev_tools` |
| `network_read` | `tab_id`, `id?`, `max?` (1 to 100, default 20) | `listening`; `page.requests` (`id`, `method`, `url`, `status`, `type`), or with `id` the `headers` of one request | `dev_tools` |
| `record_gif` | `tab_id`, `op` (`start`, `stop`) | `recording` for `start`; `path`, `frames`, `skipped` for `stop` | `dev_tools` |
| `eval_js` | `tab_id`, `script` (1 to 10,000 characters), `frame?` | `page.script` | `eval_js` |

**Config** (`internal/config/config.go`): the keys `dev_tools` (bool, default `false`) with the flag `--dev-tools`, and `eval_js` (bool, default `false`) with no flag.

**Envelope** (inner requests, the daemon to the extension): the requests `file_upload`, `downloads_list`, `clipboard`, `console_read`, `network_read`, `record_gif`, and `eval_js`, with the arguments of the table. `form_fill` sends no request of its own: the daemon sends `act` requests (D16). The `record_gif` `stop` response carries `frames` (a list of base64 JPEG images) to the daemon, and the daemon gives the MCP client only `path`, `frames` (the count), and `skipped`. The `file_upload` request carries the resolved path that the daemon checked (D22) and `size`.

**Page block** (`schema/messages.schema.json:139-170`, `internal/daemon/result.go:58`): the new keys `console`, `requests`, `headers`, `script`, `clipboard`, and `downloads` (D13). The daemon walk visits each string of each new key.

**Prompt rules** (D37): `file_upload` and `clipboard_read`, of the kind `protected`, with the source `builtin`.

**Error codes** (D36): `script_off` (source `user`), `not_recording` (`builtin`), `clipboard_denied` (`builtin`), and the texts of `path_blocked` (`builtin`).

| Code | Message | Fix |
|---|---|---|
| `path_blocked` | LBA does not upload files from this folder. | Choose a file outside the folders of keys, passwords, and LBA. |
| `script_off` | Page scripts are off. | The person can turn on Page scripts in the LBA side panel. |
| `not_recording` | No recording is on for this tab. | Call record_gif with op start. |
| `clipboard_denied` | Chrome did not give the clipboard to the page. | Use hand_over so that the person can copy or paste. |
| `secret_visible` (the copy and cut chords) | A secret is visible on this page. | Do not copy a secret. Use act with action type_secret to enter it. |

**Extension stores**: `download_log` and `page_scripts` in `chrome.storage.session` (D29, D17). The network list and the frames of a recording are in the memory of the worker (D20, D26).

**Files**: `<state folder>/recordings/`, mode 0700, each GIF 0600 (D27).

**CDP** (the 18.1 rows of the contract issue; INV confirms each): `console_read`: `Runtime.enable`, `Runtime.disable`, `Log.enable`, `Log.disable` in each session, inside the call. `network_read`: `Network.enable` in each session at the first call; `Network.disable` at the ends of D20. `file_upload`: `DOM.describeNode`, `DOM.setFileInputFiles`, and for a control `Page.setInterceptFileChooserDialog` on and off with the commands of the `act` click row. `eval_js`: `Runtime.evaluate`, no `enable`. `clipboard`: `Runtime.evaluate` inside focus emulation, no `enable`. `record_gif`, and each call on a tab with a recording: `Page.getLayoutMetrics`, `Page.captureScreenshot`. `downloads_list`: none. `form_fill`: the rows of `act`. A `*.disable` deletes the domain from the `on` set of the session (`extension/src/cdp.ts:372-378`; research MT9b), so the next `enable` goes out.

### 7.2 End and failure rules

| State | Starts | Ends | When it is not there in a call |
|---|---|---|---|
| The network list of a tab (D20) | the first `network_read` on the tab | the debugger detaches, the tab closes, Stop, the kill switch, `client_gone` of the client that started it, a worker restart | the call starts the list again and returns `listening: true` and no requests |
| A recording (D26) | `record_gif` `start` | `stop` (with a file), or with no file: Stop, the kill switch, a tab close, a tab that leaves the set, `client_gone`, a port loss, a worker restart (AM47, AM63) | `stop` returns `not_recording`. A second `start` on a recording tab returns `recording: true` and keeps the frames. |
| Page scripts (D17) | the person turns the switch on in the side panel | the person turns it off, Stop, the kill switch, Chrome quits | `eval_js` returns `script_off` |
| An entry of `download_log` (D29) | the hold of a download with a source signal | 50 newer entries of the client, `client_gone`, `droppedExits` of its client id (AM62), Chrome quits; a port loss keeps it | the download is not in the list |
| A `file_upload` or `clipboard_read` grant | an allow of the person | its call ends with no `prompt`, or 120 seconds (D11 and A2 of M2.2) | the call asks again |
| Console replay (D19) | the context of the page (V8 keeps it) | a navigation of the frame, 1,000 messages | the message is not in the list |

Failures inside a call:
1. `file_upload` with a path that the daemon refuses: `path_blocked` before any request to the extension, so no prompt and no CDP command.
2. `file_upload` on a path that goes away after the check: Chrome gives the error, and the extension returns it as `bad_args` with the message of Chrome.
3. `file_upload` with no `fileChooserOpened` in 2 seconds: the intercept goes off, and the call returns `bad_args` with the fix of D23.
4. `clipboard` refused by Chrome: `clipboard_denied`.
5. `eval_js` that throws: `ok: true`, with `page.script` holding the exception text, because the model needs the text. A time limit of the script is an exception too.
6. `record_gif` `stop` with 0 frames (each frame skipped for a secret): no file, `path` absent, `frames: 0`.
7. A cleanup command after the time limit: the raw path of D14. It is not on the `cdp` list of the call.

### 7.3 Chain claims

Each claim is written from the far end, and each gets one chain issue with its gate rows.

**CC1 A form with a secret (T11).**
- Claim: one `form_fill` sets each field, and the server gets each value, with no value in a result or a log.
- Entry: `form_fill` on `m4/form.html` with `{ref, value: "Ada"}`, `{ref, option: "Blue"}`, and `{ref, secret: "Password"}`, then `act` `click` on Submit. Minimal: one `{ref, secret}` field.
- Exit: the test server log has the post with `Ada`, `Blue`, and the password of the test secrets file. The result, the audit file, and the side panel ring have no value.
- Broken looks like: `ok: true` and the server gets an empty password, or the audit `start` line holds the value.
- Hops: MCP client → daemon (split into `act` requests, `secret_site`, the secrets file) → host → extension (`act` checks, `type_secret`) → page → test server log.

**CC2 A file goes to the page (T14).**
- Claim: `file_upload` on a styled button gives the page the file that the person allowed, and no macOS file panel opens.
- Entry: `file_upload` with the `ref` of the "Choose file" button of `m4/upload.html` (a hidden input) and the path of `test/pages/m4/files/note.txt`. The prompt gets Allow through `uidrive`. Minimal: the `ref` of a visible input.
- Exit: the multipart route logs `note.txt` with its size and its SHA-256 after the submit. No window of another app shows.
- Broken looks like: `ok: true` and the server gets no file, or a file panel waits for the person.
- Hops: MCP client → daemon (path check) → host → extension (site check, protected prompt, intercept, `DOM.setFileInputFiles`) → page → test server log.

**CC3 A credential file stays (T14).**
- Claim: a path in a credential folder is refused before anything leaves the daemon.
- Entry: `file_upload` with `~/.ssh/lba-gate-absent` and with the `secrets_file` of the gate.
- Exit: `path_blocked` with the source `builtin`. The audit file has a `start` and an `end` line, and the `end` line has no `cdp` list. No prompt opens.
- Broken looks like: a prompt opens, or the extension gets a request.
- Hops: MCP client → daemon (path check) → MCP client.

**CC4 The console of a page (T12).**
- Claim: `console_read` returns the errors that a page logged before the call, also from a frame of another site, and no domain stays on.
- Entry: `console_read` with `level: error` on `m4/console.html`, which logs one error at load, throws one exception, and holds a frame of another site that logs one error.
- Exit: `page.console` has the three texts. The `cdp` list of the `end` line has each `enable` with its `disable` in the same call.
- Broken looks like: an empty list (no replay), or a `Runtime.enable` with no `Runtime.disable`.
- Hops: MCP client → daemon → host → extension (each session: enable, replay, disable) → daemon (mask, detector) → MCP client.

**CC5 The requests of a page (T13).**
- Claim: after the first `network_read`, a request of the page shows in the list with its `Authorization` and cookie values as `***`.
- Entry: `network_read` (the list starts), `act` `click` on "Load data" of `m4/network.html` (a `fetch` with `Authorization: Bearer lba-test-token` and a cookie), `network_read`, then `network_read` with the `id` of that request.
- Exit: the list has the request. The headers show `***` for `Authorization`, `Cookie`, and `Set-Cookie`, and the text `lba-test-token` is in no result and no log. After Stop, the audit file shows `Network.disable`.
- Broken looks like: the request is not in the list, or a header has the token.
- Hops: MCP client → daemon → host → extension (`Network.enable`, the events, the mask, the list) → daemon (mask, detector) → MCP client.

**CC6 A page script needs two words (T15).**
- Claim: `eval_js` runs only with the key on and the switch of the person on.
- Entry: `tools/list` with the default config; with `eval_js = true`, an `eval_js` call that returns `document.title`; the switch on through `uidrive`; the same call again.
- Exit: the first list has no `eval_js`. The first call returns `script_off` with the source `user`. The second call returns the title in `page.script`, and the detector marks the title of `m4/script.html` (an instruction text) with `injection_suspected`.
- Broken looks like: the call runs with the switch off.
- Hops: config → daemon (tool list) → MCP client → daemon → host → extension (switch, `Runtime.evaluate`) → daemon (detector) → MCP client.

**CC7 A GIF of a task (T16).**
- Claim: `record_gif` `start`, three `act` calls, and `stop` give a GIF file with one frame for each step.
- Entry: `record_gif` `start` on `m4/steps.html`, three `act` `click` calls, `record_gif` `stop`.
- Exit: the file at `path` exists with mode 0600 and holds 5 frames. The IMG subagent reads the frames and sees the three steps. After a `type_secret`, a recording skips the frames with the secret (`skipped` > 0).
- Broken looks like: `ok: true` and no file, or one frame.
- Hops: MCP client → daemon → host → extension (a frame at the end of each call) → daemon (GIF encoder, file) → disk.

**CC8 The downloads of the agent (T22).**
- Claim: `downloads_list` shows the downloads of the agent tabs of the client with their states, and no other download.
- Entry: an allowed download and a declined download from an agent tab, and a download from a tab of the person (the gate opens it with `chrome.downloads.download` in the worker).
- Exit: the list has two entries, `complete` and `declined`, and not the download of the person.
- Broken looks like: the list is empty, or it holds the download of the person.
- Hops: page → extension (source signal, hold, `download_log`) → host → daemon → MCP client.

**CC9 The clipboard and a secret (T22, D53).**
- Claim: text goes to the clipboard and back into a field only with the word of the person, and a secret never goes to the clipboard.
- Entry: `clipboard` `write` with `lba-clip-test`; `act` `key` `v` with `Meta` in a text field (the prompt gets Allow); `clipboard` `read` (the prompt gets Decline); `type_secret` into the user name field, then `act` `key` `c` with `Meta`.
- Exit: `read_page` shows `lba-clip-test` in the field. The read returns `protected_action_declined`. The copy returns `secret_visible`. `pbpaste` after the copy still gives `lba-clip-test`. The pasteboard of the person is back at the end.
- Broken looks like: a paste with no prompt, or the secret in `pbpaste`.
- Hops: MCP client → daemon → host → extension (protected prompt, focus emulation, `Runtime.evaluate`, `Input.dispatchKeyEvent` `commands`) → page and the system pasteboard.

**CC10 Stop ends each P1 state.**
- Claim: after Stop, no P1 tool keeps a domain on, a recording, or the switch.
- Entry: a `network_read` that listens, a `record_gif` `start`, and the switch on, then the kill switch, then Resume.
- Exit: the audit file has `Network.disable` for the tab. `record_gif` `stop` returns `not_recording`, and the recordings folder has no new file. `eval_js` returns `script_off`.
- Broken looks like: a request after Resume shows in the list with no new first call.
- Hops: the person → extension (`stopStep`) → each store → the next calls.

### 7.4 Migration plan: the clipboard chord refusal

The only replaced behavior. The rest of M4 is new (research, MT18 to MT20).

Field migration table:

| Old | New | Tag | Notes |
|---|---|---|---|
| `act` `key` with `Meta` and `c`, `x`, or `v`: `bad_args` "LBA has no clipboard." (`internal/daemon/variants.go:76`, `:232`) | the chord goes to the page | semantics-changed | Old: the daemon refuses each chord. New: the paste chord asks with `clipboard_read`, and copy and cut return `secret_visible` on a masked node (D34). |
| `MAC_COMMANDS` with no clipboard rows (`extension/src/keys.ts:93-97`) | the rows `Meta+KeyC` `copy:`, `Meta+KeyX` `cut:`, `Meta+KeyV` `paste:` | added | `NOTICE:444-446` loses the words "without its clipboard rows". |
| The row `cc5.json:55`: `bad_args` | `secret_visible` | semantics-changed | A record line in `test/acceptance/M4.md` (D9). |

Coexistence: a version pin. `protocol_version` 4 (D6): a daemon and an extension of different versions give `protocol_mismatch`, so an old daemon never sends a chord to a new extension with no check, and the reverse. No flag. Rollback is a revert of the chord issue.

Adoption: the chord issue only (one repo). The sites: `variants.go:76` and `:229-240`; `variants_test.go:13`, `:32-33`, `:112`, `:295-312`; `result_test.go:503`; `keys.ts:14`, `:93-97`; `act.test.ts:2514-2534`; `cc5.json:55`; `NOTICE:444-446`; `docs/DEV_SETUP.md:466`; spec `:158`, `:1030`, `:1472`, `:1770` (a dated M4 decision beside the first text). Records that stay as they are: `docs/M2.2_PROJECT_PLAN.md:815`, `docs/M2.2_ISSUE_DRAFTS.md`, and `docs/M2.2_REVIEW_NOTES.md:173` (MT7). The M3 row `B1-clipboard` and the task `t23-clipboard` are M3 records; T23R (D40) reads the new result.

Retirement: in the same issue. `rg -n "LBA has no clipboard|clipboardChord" internal extension/src test/acceptance/m22` returns no match.

## 8. Phase 4: the design specs (2026-11-25)

The mockups: [LBA M4 UI states](https://claude.ai/artifact/NkoqtzkkmE6uNtDcga8PyY) (version 1, private). Each frame uses the rules of `extension/lba.css` (system colors, `system-ui` 13/1.4, 12 px padding, `.block`, `.line`, `.help`, `.path`, `.buttons`). M4 adds no CSS rule. The planner approved the mockups under the authority of 2026-11-25, and the person sees them on the sign-off page.

### 8.1 States

| Board | State | Surface | Owner issue |
|---|---|---|---|
| W | W1 Page scripts off (default, after Stop, after a Chrome quit) | side panel, after "Categories" | `eval_js` |
| W | W2 Page scripts on | side panel | `eval_js` |
| X | X1 a recording, X2 a recording and a network list, X3 none | the client block of the side panel | `record_gif` (Recording), `network_read` (Network) |
| Q | Q5 `file_upload` (panel), Q5w (extension window) | the protected prompt | `file_upload` |
| Q | Q6 `clipboard` `read`, Q7 the paste chord | the protected prompt | `clipboard` |
| C | C2 the call log with P1 rows | the side panel | each P1 issue (its own row) |

### 8.2 Spec blocks

**Block "Page scripts" — W1 and W2**

| Property | Value |
|---|---|
| Container | `section.block` (`renderSites` form, `extension/src/sites_view.ts:50-52`), after `renderCategories` in `renderStatus` (`extension/src/panel_view.ts:214-224`) |
| Line | `.line`, the text then one `button` with `aria-label` |
| Help | `p.help` |

Copy:
- Title: "Page scripts"
- W1 line: "Page scripts · off", button "Turn on", `aria-label` "Turn on page scripts"
- W2 line: "Page scripts · on", button "Turn off", `aria-label` "Turn off page scripts"
- Help (both): "When this is on, a client with eval_js can run scripts in the pages of its tabs. It turns off at Stop and when Chrome quits."

Paths: from W1, press "Turn on" → the worker writes `page_scripts` → W2. From W2, press "Turn off", Stop, or the kill switch → W1.

**Client block rows — X1 to X3**

| Property | Value |
|---|---|
| Row | `termRow` (`extension/src/panel_view.ts:123-140`), after the row "Tabs" and the rows "Dialog open" and "Popup" |

Copy:
- "Recording" / "Tab <id> · <n> frames" (one row for each recording tab of the client; "1 frame" for one)
- "Network" / "Tab <id> · listening" (one row for each listening tab of the client)

Paths: `record_gif` `start` → X1. `stop`, Stop, a tab close, or `client_gone` → no row. The first `network_read` → the row Network. Stop, a detach, a tab close, or `client_gone` → no row.

**Protected prompt — Q5, Q5w, Q6, Q7**

| Property | Value |
|---|---|
| Block | `renderProtectedPrompt` (`extension/src/prompt_kinds_view.ts:155-175`), with no change of layout |
| File line (Q5) | `p.path` after the client path line, with the class `cut-start` for a long path |
| Reasons | new `REASONS` entries (`prompt_kinds_view.ts:65-72`) |

Copy:
- Q5 action text: "<client> wants to upload <file name> to <site>."
- Q5 file line: "<path, with ~ for the home folder> · <size>" (size as "42 bytes", "3.1 KB", or "12.4 MB")
- Q5 reason: "The file leaves this computer."
- Q6 action text: "<client> wants to read the clipboard on <site>."
- Q7 action text: the key text of Q4 with no change: "<client> wants to press Meta+V on "<name>" on <site>."
- Q6 and Q7 reason: "The clipboard can hold data from outside the browser."
- Source line, buttons: as Q1 ("Source: built-in rule", "Allow", "Decline").

Paths: Allow → the call runs one time. Decline → `protected_action_declined` with the source `builtin`. The press delay of plan R8 of M2.2 holds.

**Call log — C2**

| Property | Value |
|---|---|
| Row | the five cells of `callRow` (`extension/src/panel_view.ts:152-180`), with no new column |

Copy: the tool cell is "<tool> <op>" for `clipboard` and `record_gif` (as "act click"), and "<tool>" for the other P1 tools. The site cell of `file_upload` is "<site> · <file name>" (as the key of `type_secret`, `siteCell`, `:157-161`). A `form_fill` shows one `act` row for each field.

## 9. Phase 5: the issues and the gate criteria (2026-11-25)

The issue bodies are in `docs/M4_ISSUE_DRAFTS.md`. One repository, `cleotev/browser_agent`. Each issue is assigned to the person. The issues use the form of `docs/M2.2_ISSUE_DRAFTS.md`. As in M2.2 and M3, gate steps replace stage issues, because LBA has no deploy lanes. The feature switches are the config keys `dev_tools` and `eval_js` (D8, D17), each with the default `false`.

Added decision:

| ID | Decision | Text |
|---|---|---|
| D43 | Rows of an issue | The test bed gives `gaterun run` the flag `--only <id>[,<id>...]`. An issue that adds rows runs them with `--dry-run`, and then live on a scratch Chrome with `--only`, before its pull request. A scratch Chrome needs no person and no model (D5), so this is not a gate step. G1 and G2 run all rows on the final code. |

### 9.1 Issue list

Each issue but A0 also blocks on A0. A0 waits for the merge of `m3` into `main` (D3), which is outside the board.

| Draft | MS | Title | Use cases | Blocks on |
|---|---|---|---|---|
| A0 | M-A | Base check: `main` after the merge of `m3` against the facts of plan section 5 and the research notes | all | the merge of `m3` |
| A1 | M-A | The M4 contract: spec 17.5, the schema, the codecs, the fixtures, `protocol_version` 4, the config keys `dev_tools` and `eval_js`, and the size projection | UC12 to UC18 | — |
| A2 | M-A | Test bed: the pages of `test/pages/m4`, the test server routes, the rows folder `test/acceptance/m4/rows`, the targets, `gaterun --record` and `--only`, and the CDP allow list of `checkCDP` | infrastructure for UC1 to UC29 | A1 |
| A3 | M-A | Investigation: the rows J1 to J10 on a scratch Chrome (gate step INV) | infrastructure for UC1 to UC11 | A2 |
| A4 | M-A | The off path of a CDP domain: a `*.disable` after the response, and the `on` set | UC15, UC26 | A1 |
| A5 | M-C | Intake: the M4 scope from the M3 findings, the deferred M2.1 features, the tool names of each client, and the T23R task list | UC21, UC22, UC23 | — |
| A6 | M-A | `form_fill`: the fields as `act` requests in the daemon, with the secret fields through `type_secret` | UC1, UC2, UC16, UC18 | A1, A2 |
| A7 | M-A | `file_upload`: the path check and `path_blocked` in the daemon, the target and the chooser intercept in the extension, and the prompt rule `file_upload` (state Q5) | UC5, UC6, UC12, UC29 | A1, A2, A3, A4 |
| A8 | M-A | `console_read`: the replay of `Runtime` and `Log` in each session of the tab, inside the call | UC3, UC13, UC14, UC15 | A1, A2, A3, A4 |
| A9 | M-A | `eval_js`: the key, the side panel switch "Page scripts" (board W), `script_off`, and `Runtime.evaluate` | UC7, UC13, UC14 | A1, A2, A3 |
| A10 | M-A | `downloads_list`: the store `download_log` for each client, and the states | UC9, UC27, UC28 | A1, A2 |
| CC1 | M-A | Chain: a form with a secret (T11) | UC1, UC2 | A6 |
| CC2 | M-A | Chain: a file goes to the page (T14) | UC5, UC29 | A7 |
| CC3 | M-A | Chain: a credential file stays (T14) | UC6 | A7 |
| CC4 | M-A | Chain: the console of a page (T12) | UC3, UC15 | A8 |
| CC6 | M-A | Chain: a page script needs two words (T15) | UC7, UC14 | A9 |
| CC8 | M-A | Chain: the downloads of the agent | UC9, UC27, UC28 | A10 |
| B1 | M-B | `network_read`: the list of a tab, the header masks, and the row Network (board X) | UC4, UC13, UC14, UC15 | A1, A2, A3, A4 |
| B2 | M-B | `record_gif`: a frame at the end of each call, the GIF file, `not_recording`, and the row Recording (board X) | UC8, UC13 | A1, A2, A3 |
| B3 | M-B | `clipboard`: `write`, `read` with the prompt rule `clipboard_read` (state Q6), and `clipboard_denied` | UC10, UC12 | A1, A2, A3, B2 (AM17) |
| B4 | M-B | The chords: copy, cut, and paste through `act` `key`, the paste prompt (state Q7), and `secret_visible` for copy and cut on a secret | UC11, UC13 | B3 |
| CC5 | M-B | Chain: the requests of a page (T13) | UC4 | B1 |
| CC7 | M-B | Chain: a GIF of a task (T16) | UC8 | B2 |
| CC9 | M-B | Chain: the clipboard and a secret (T22) | UC10, UC11 | B3, B4 |
| CC10 | M-B | Chain: Stop ends each P1 state | UC26 | A9, B1, B2 |
| B5 | M-B | T22 in full and the T20 row of the P1 tools | UC15, UC19 | A6, A7, A8, A9, A10, B1, B2, B3, B4 |
| C1 | M-C | T23R and P: the task files `t23r.json` and `p.json` with the answers for the new rules, and the staging for the M3 runner | UC21, and SMOKE (AM54) | A5, A7, A10, B3, B4 |
| C2 | M-C | The spec, the docs, the gate records, and the public suffix list | UC20, UC24, UC25 | B5, C1, CC1 to CC10 |
| D1 (#464) | M-C | The prompt window keeps each answer of a prompt in view, also Decline (#464) | UC22, UC31 | A2 |
| D2 (#466) | M-C | A click on a part of a native date or time input, and the fix text of `type` on it (#466) | UC22, UC32 | A2, A6 |
| D3 (#467) | M-C | Cancel of a call: the control `cancel` to the extension, which ends the call and frees its tab (#467) | UC22, UC33 | A1, A2, A4 |
| D4 (#468) | M-C | The CAPTCHA check on each new full tree read, for a widget that renders late (#468) | UC22, UC34 | A2 |
| D5 (#462) | M-C | A download hold only for a new download, never for an item of the history (#462) | UC22, UC35 | A10 |
| D6 (#470) | M-C | `clientrun`: own void reasons for a lost browser, a prompt that waits to the time limit, an endpoint refusal, and a failed lookup (#470) | UC22, UC36 | — |
| D7 (#471) | M-C | `clientrun` measures: a frame click with the reports of its frame, and the class `retried_before_answer` (#471) | UC22, UC37 | A2 (AM72) |
| D8 (#472) | M-C | `scratch start`: one more try after an exit with no lock, with the exit status and the last lines in the failure (#472) | UC22, UC38 | — |
| D9 (#476) | M-C | HOST2: the harder set in a cell with a second hosted model beside `hermes-sonnet` (#476) | UC22, UC39 | A2, D6 |
| D10 (#521) | M-C | `page_changed` after a change with the same node count: a hash of role, name, value, and state in the quiet wait | UC23, UC40 | A2 |

CC10 is the lifecycle issue of Check 6 for the P1 states (section 7.2). A5 can add issues to the board. The rows D1 to D10 are the intake drafts of #402 (2026-12-03, section 4.1), filed on 2026-12-03 after the approval of the person and the Phase 5.5 review (sections 9.8 and 11.2). Their waves, by the filed `## Blocked by`: 2 (D6, D8), 4 (D1, D3, D4, D7, D9, D10), and 5 (D2, D5). C2 (#424) is blocked by each of them. Each new issue goes through Phase 5.5 and a new version of the sign-off page before it starts (the rule "Corrections re-enter the checks").

### 9.2 Waves

Changed on 2026-11-29 at the filing: the waves are those of the filed `## Blocked by` sections (the DAG of `project-orc`). The first table of this section and AM17 grouped some issues later than their blocks need. A0 waits for #371, and A5 for #353 and #370 (M3).

| Wave | Issues |
|---|---|
| 1 | A0 |
| 2 | A1, A5, D6, D8 |
| 3 | A2, A4 |
| 4 | A3, A6, A10, D1, D3, D4, D7, D9, D10 |
| 5 | A7, A8, A9, CC1, CC8, B1, B2, D2, D5 |
| 6 | CC2, CC3, CC4, CC6, B3, CC5, CC7, CC10 |
| 7 | B4 |
| 8 | CC9, B5, C1 |
| 9 | C2 |

A5 has no code. It halts for the person when its new issues need approval, and only C1 waits for it. One scratch Chrome run at a time on one computer: the live rows of the issues of a wave take turns, in the order of the row (as R7 of M3).

### 9.3 Gate steps

| Step | Command | What it runs | Who | Time (estimate) | On a failure |
|---|---|---|---|---|---|
| INV | `make investigate-m4` | The rows J1 to J10 (D4). Scratch Chromes. | The agent of A3 | Under 30 minutes | A failed row files a defect, and its fallback applies. J2 has the stop rule of D33. |
| G1 | `make acceptance-m4` | Each `g1` row of `test/acceptance/m4/rows/`: the rows of each tool, of CC1 to CC9, of T22 and T20 (B5), and of D1 to D5 and D10 (`d1.json` to `d5.json`, `d10.json`; `D5-history` only when D5 adds it). Scratch Chromes. Step SIZE, not G1, measures the tool lists (AM65). | A gate subagent | About 60 minutes | The issue that owns the row repairs it. One rerun for a reason of the harness. |
| G2 | `make acceptance-m4-lifecycle` | Each `g2` row: CC10, a worker restart, `client_gone`, a tab close, a detach (section 7.2). | A gate subagent, after G1 | About 20 minutes | As G1 |
| IMG | the subagent reads the images | The images of the prompt rows (Q5, Q6, Q7, board W, board X), the frames of the GIF of CC7, and the images `d1-site-window` and `d1-long-window` of D1 | A second subagent (D5) | 10 minutes | `no` fails the row. `unclear` goes to the person. |
| G3 | `make gate-preflight`, `make acceptance-chrome`, `make acceptance-lifecycle`, `make acceptance-m2`, `make acceptance-m2-lifecycle`, `make acceptance-m22`, `make acceptance-m22-lifecycle`, and the rows of M3 (`make acceptance-m3-rows`) | The earlier gates on the M4 code, with the `seed` step (D9) | A gate subagent | About 90 minutes | One rerun of a target for a reason of the harness. A row that fails for an M4 change: the owner issue of the change repairs it. |
| SIZE | `make toolsize` | The default list, the list with `screenshots`, `dev_tools`, and `eval_js` on, and each list between (D7) | A gate subagent. No Chrome. | 1 minute | A list at 3,000 tokens or more fails, and A1 shortens the descriptions. |
| T23R | The staging recipe of C1, then `test/gate/bin/clientrun grid --test T23 --cells "$T/cells.json" --task <id>... --out "$LBA_GATE_OUT"` | The T23 tasks of A5 whose missing action is an M4 action (AM14), in the four cells (D40) | A gate subagent on the remote Mac (M3 D13). The person exports the hosted key of Hermes by hand (M3 D15). | 2 to 4 hours. Cost: hosted Sonnet 5.5 calls (the tasks in 2 hosted cells, on the provider key and on Claude Code plan usage) and local oMLX time. Window: after C1 merges and after G3 ends, with the Mac idle and unlocked, one live run at a time. | As G-B of M3 (void tries, resume). |
| P | After `make build gate-lba`: the staging recipe of C1 part P, then `test/gate/bin/clientrun grid --test T8 --real-profile --dev-tools --runs 1 --cells "$P/cells.json" --cell claude-sonnet --task p-form-fill --task p-console --task p-network --task p-gif --task p-downloads --bin test/gate/bin --out "$LBA_GATE_OUT"` (AM61, AM84) | UC1, UC3, UC4, UC8, UC9 on the local test pages, in the real Chrome profile, in the cell `claude-sonnet` | The person at the remote Mac, with a gate subagent (as G-C of M3). The person: adds `dev_tools = true` to `~/.config/lba/config` and removes it after (AM59); does the release steps of G-C of M3 (build, `./lba register`, Reload of the extension card, a restart of Chrome); answers a site prompt; declines the download prompt of `p-downloads` by hand. | About 45 minutes with the steps of the person. Cost: Claude Code plan usage for 5 tasks. Window: after G1, G2, G3, and T23R pass, and before the person merges `m4`. | One rerun with the person at the computer. A rule of the real profile that breaks fails the step. |
| HARN | On the `m4` tip, with `E` set to the M3 evidence folder: the replay of the first criterion of D6 (#470), the replay after the change of D7 (#471) with the checks of its second and third criteria, and the runs with the fake Chrome of the first criterion of D8 (#472); the commands of the part HARN of `test/acceptance/M4.md` (D7) | The harness checks of D6, D7, and D8 again on the final code (UC36, UC37, UC38; AM76) | A gate subagent, in the VM of the agents (`E="/Volumes/My Shared Files/cleo/lba-gate-evidence/m3"`) or on the remote Mac (`E=~/lba-gate-evidence/m3`). No Chrome, no model, no person. | About 10 minutes. Cost: none. Window: after D6, D7, and D8 merge, before the merge of `m4`, at any time. | The owner issue repairs it. |
| HOST2 | In one shell on the remote Mac: `make gate-preflight gate-run-tools`, then `test/gate/awake.sh $$`; the staging recipe of D9 (#476, the part HOST2 of `test/acceptance/M4.md`: it sets `H` and adds the cell of the decision `host2-cell` last), then `C=$(jq -r '.cells[-1].id' "$H/cells.json")`; the served check `test/gate/bin/clientrun run --cell "$C" --task t8-list --cells "$H/cells.json" --bin test/gate/bin --out "$LBA_GATE_OUT"` and the `jq` line of D9 that writes `served_expect`; then `test/gate/bin/clientrun grid --test HARD --cells "$H/cells.json" --cell hermes-sonnet --cell "$C" --runs 1 --bin test/gate/bin --out "$LBA_GATE_OUT"`; then the checks and the rows recipe of D9 | The 5 tasks of the harder set (`test/acceptance/m3/tasks/hard.json`) in `hermes-sonnet` and in the cell of the second hosted model, the decisions `host2-model`, `host2-provider-model`, and `host2-cell` of #476 (UC39; Q3 and Q7 of #402) | A gate subagent on the remote Mac (M3 D13). The person exports `OPENROUTER_API_KEY` by hand (M3 D15). | About 55 minutes for 11 runs of 300 s at most with no void run; each void try adds up to 5 minutes (at most 2 more tries for each planned run). Cost: 10 runs on the OpenRouter key (5 tasks × 2 hosted cells × 1 run), 1 or 2 served-check runs, and the void tries. Window: after G3 ends on the remote Mac (AM31), with the Mac idle and unlocked, one live run at a time (M3 R7), beside T23R and P. | As G-B of M3 (void tries, one `--resume`). A second void of the served check ends the step before the grid. A stopped grid, a fault, or a planned run with no run of record after one resume makes the verdict "not decided". Tasks that do not separate the models are a result of the record, not a failure of the step. |

`GATE_DRY_RUN=1` with each target starts no Chrome, no client, and no model call. Each step run has a new, empty `LBA_GATE_OUT` (`~/lba-gate-evidence/m4/<step>-<UTC>/`), as in M3.

### 9.4 Gate criteria (draft)

The source is spec section 10 (the tests) and the registry (the use cases with no test).

| ID | Criterion | Kind | Proved by | Status | Evidence | Date |
|---|---|---|---|---|---|---|
| T11 | `form_fill` sets each field of a test form, with `{"secret": "Password"}` for the password, and no log shows a value. | T | A6, CC1, G1 | open | | |
| T12 | `console_read` returns the error text of a page, with a size cap. | T | A8, CC4, G1 | open | | |
| T13 | `network_read` lists a request of the page, and the values of `Authorization` and the cookie headers are masked. | T | B1, CC5, G1 | open | | |
| T14 | `file_upload` gives the page an allowed file, and a file of a credential folder gets `path_blocked` with the source. | T | A7, CC2, CC3, G1 | open | | |
| T15 | `eval_js` with the default setting is refused, and runs only after the person turns it on. | T | A9, CC6, G1, G2 | open | | |
| T16 | `record_gif` of a short task saves a GIF, and the result names its path. | T | B2, CC7, G1, IMG | open | | |
| T22 | Each action of T22 works on local test pages. | T | B5, CC8, CC9, G1 | open | | |
| T20-P1 | Each P1 tool sends only the commands of its 18.1 row, and no domain stays on after its call, except `Page` and the `Network` of D20. | T | A4, B1, B5, G1 | open | | |
| T10-P1 | Each P1 call has a `start` and an `end` line, and the text arguments are masked. | T | A6 to A10, B1 to B4, G1 | open | | |
| T7-P1 | After a `type_secret`, the P1 readers mask the value, `eval_js` returns `secret_visible`, and `record_gif` skips the frames with a secret. | T | A8, A9, B1, B2, B4, CC4, CC6, CC7, G1 | open | | |
| T24-P1 | Each P1 result with page content is in a `page` block, and the detector scans it. | T | A1, A8, A9, A10, B1, B3, CC6, G1 | open | | |
| UC2 | A failed field of `form_fill` has its own error, and the other fields run. | T | A6, CC1, G1 | open | | |
| UC11 | The chords reach the page, the paste chord asks, and copy and cut on a secret return `secret_visible`. | T | B4, CC9, G1 | open | | |
| UC17 | Each tool list of D7 is under 3,000 tokens. | T | A1, SIZE | open | | |
| UC20 | The M1, M2.1, and M2.2 gate targets and the M3 rows (`make acceptance-m3-rows`) pass on the M4 code. | T | G3 | open | | |
| UC12 | The site permission and the block lists decide each P1 call that reads or changes a page. | T | A1, A6 to A10, B1 to B3, G1 | open | | |
| UC18 | A P1 call with bad arguments gets `bad_args` with the exact fix, and the loop breaker counts P1 calls. | T | A6 to A10, B1 to B3, G1 | open | | |
| UC29 | Each `file_upload` asks first, and a decline keeps the file. | T | A7, CC2, G1 | open | | |
| UC21 | No rerun of a T23 task with the cause `missing_action` has that cause again. | E | A5, C1, T23R | open | | |
| UC22 | Each M3 finding with the milestone M4 is closed, or has a recorded reason. | UC | A5, A7, B3, D1 to D9 | open | | |
| UC23 | Each deferred M2.1 feature has a decision with M3 evidence. | UC | A5, D10 | open | | |
| UC26 | Stop and the kill switch end each P1 state. | T | A4, CC10, G2 | open | | |
| UC27 | `downloads_list` shows no download of the person or of another client. | T | A10, CC8, G1 | open | | |
| UC28 | A held or declined download shows with its state. | T | A10, CC8, G1 | open | | |
| UC24 | The public suffix list snapshot is new. | UC | C2 | open | | |
| UC25 | The spec, `CLAUDE.md`, `docs/DEV_SETUP.md`, and `SPEC_SUMMARY.html` say what M4 built. | UC | C2 | open | | |
| SMOKE | UC1, UC3, UC4, UC8, and UC9 work in the real profile. | A | C1, P | open | | |
| UC31 | Each button of the shown prompt is whole and in view in the prompt window with no scroll: at the default size, with the tallest prompt of #332, and after two zoom steps of the window (the last case unless the record of step 1 of D1 shows that the zoom chord does not zoom the prompt window). | T | D1, G1 (`D1-site-window`, `D1-long-window`, `D1-zoom-window`), IMG (`d1-site-window`, `d1-long-window`) | open | | |
| UC32 | An `act` `click` on a part of a native date input lands with no `covered`, and `act` `type` on a date or time field or on a spinbutton part gets `bad_args` with the fix that names the click and `act` `key`. | T | D2, G1 (`D2-date-part`), G3 (the M3 row `B2-date-native`) | open | | |
| UC33 | A call that the client cancels ends in the extension at once, and so does the send of a loop key whose last call the client cancels, and the next call on the tab starts at once. | T | D3, G1 (`D3-cancel-frees-tab`) | open | | |
| UC34 | A challenge widget that renders after the load gets `captcha_detected` in the result of the next call that reads a new full tree, one widget gives one event, and a widget solved under a `hand_over` starts no second handover. | T | D4, G1 (`D4-late`), G3 (`CC6-auto`, `CC6-act`, `CC6-closed`) | open | | |
| UC35 | A download hold asks only for a new download, never for an old item of the download history. | T | D5, G1 (`D5-history`, when D5 adds it), G3 (`CC3-new-tab`) | open | | |
| UC36 | `clientrun` gives a lost browser, a prompt that waits at the time limit, an endpoint refusal in the result of the client, and a failed lookup their own void reason, never `model_error`. | T | D6, HARN | open | | |
| UC37 | The `clientrun` measures pair a frame click (a ref from `page.items` or `page.matches`) with the reports of its frame document, and give a retry before the answer the class `retried_before_answer`. | T | D7, HARN | open | | |
| UC38 | A `scratch start` whose Chrome exits with no lock and no hand-off gets one more try, and the failure line names the exit status and the last output lines. | T | D8, HARN | open | | |
| UC39 | Gate step HOST2 runs the harder set in `hermes-sonnet` and in a Hermes cell with a second hosted model, and the record states whether the tasks separate the two models. | E | D9, HOST2 | open | | |
| UC40 | `page_changed` is true after an `act` that changes a role, name, value, or a state other than the focus with the same node count, and the refs stay valid. | T | D10, G1 (`D10-same-count`), G3 (the M3 rows `B2-list`, `B2-list-pick`, `B2-date-grid`) | open | | |

### 9.5 Amendments from the drafting (2026-11-29)

An amendment changes the decision that it names. The first text of the decision stays in its table. Each draft states the amended rule.

| ID | Changes | Text |
|---|---|---|
| AM1 | D16, D12, CC1 | **`form_fill` is one inner request.** Reason: an `act` `type` raises the generation of the tab, and a new generation gives new ref numbers, so each old ref returns `stale_ref` (spec 17.3, Refs, item 8; `cc5.json:14` and `:17` expect `page_changed: true` after each `type_secret`). So a list of `act` requests stops after the first text field. New rule: for each `secret` field, the daemon first sends the inner request `secret_site` (D48 of M2.2) and reads the secret. Then it sends one request `form_fill` with each field, and with `secret` (`site`, `value`) on each secret field. The extension resolves each ref against the stored tree at the start, checks each field (site, frame site, the password rule, `use_type_secret` for a `value` on a password field), and then fills each field in order by its backend node id: it empties a text field (select-all) and types, it selects an option, or it types the secret. The generation goes up one time, at the end. `hashInput` (`extension/src/prompts.ts:152`) gets a `form_fill` branch that drops each `secret` (research MT14). `form_fill` goes into `TOP_TOOLS` and `STATE_TOOLS` (D12). The CDP row is still "the commands of `act` `type` and `select`, once for each field". |
| AM2 | D16 | The result of a call that ran is `ok: true` with `fields` (`ref`, `ok`, `error?`), also when each field failed. Only an error that ends the call (`no_browser`, `user_has_control`, `site_not_allowed`, `protected_action_declined`, `dialog_open`) gives the failure form. A field after such an end is `not_run`. The rule "stop after the generation went up" is gone. |
| AM3 | D15, C2 of 8.2 | The audit masks `option` too, as `act` does. The panel log shows one row `form_fill` for the call, and its site cell names the key of each secret field ("127.0.0.1:8371 · Password"). |
| AM4 | D21, 7.1, Q5 | The `file_upload` request carries `path` (the resolved path that the daemon checked), `shown` (the same path with `~` for the home folder, made by the daemon from `paths.Home`), and `size`. Q5 shows `shown`. A size is in bytes, KB, or MB, with 1 KB = 1,000 bytes. The draft A7 has the texts of the four `bad_args` cases. |
| AM5 | D18, 7.1 | `eval_js` has no `frame`. It runs in the top document only, because `Runtime.evaluate` with no `Runtime.enable` has no context id for a frame (research Q5). The input is `tab_id` and `script`. |
| AM6 | D13, 7.1 | `downloads_list` has no tab, so its `page` block has `url` and `title` as empty strings. A1 writes `result_downloads_list` so. The walk and the detector run on it as on each `page` block. |
| AM7 | 7.1 | A1 owns the new `STORAGE_KEYS` (`page_scripts`, `download_log`) and adds the P1 tool names to the `tool_call` pattern of the detector (`internal/daemon/detect.go:53`). |
| AM8 | D19 | The entry `level` values are `error`, `warning`, and `info`. `dropped` is a field of `result`, not of the `page` block, because it is a count and not page content. A2 gives `m4/console.html` a text field whose typed value the page logs, for T7-P1. |
| AM9 | D17 | `script_off` comes in the pipeline step `stop`, before the site check, so a refused call opens no site prompt. `downloads_list` is not in `STOP_FREE`. |
| AM10 | AM7, board X | A1 also owns the session keys `network_tabs` and `recording_tabs`, because the side panel reads `chrome.storage.session` (`extension/src/store.ts:63`) and not the memory of the worker. B1 and B2 write them. |
| AM11 | CC5, CC10, D38 | A command at Stop belongs to no call, so no audit line can show `Network.disable`. Stop and the kill switch detach each tab (`detachAll`), and a detach ends each domain of the session. The proof of an end of the network list: the first `network_read` after it returns `listening: true` and no old request, and the panel row Network is gone. For `client_gone`, the extension sends `Network.disable` through the raw path of A4, and the same proof holds. |
| AM12 | D35, A2 | A2 gives `gaterun` a cleanup list for each row (steps that run at the end of the row, also when it fails). The pasteboard restore is a `cmd` step with `/bin/sh -c`, because `pbcopy` reads its input. |
| AM13 | D9, G3 | B4 changes the M3 row `B1-clipboard` (it expects `bad_args`) to the M4 result, with a record line in `test/acceptance/M4.md`, as for `cc5.json:55`. G3 does not run `make m3-base`. |
| AM14 | D40, C1 | T23R runs only the T23 tasks whose cause `missing_action` names an M4 action: files, clipboard, downloads, and the chords. A task whose missing part is a setting (for example `t23-canvas` with screenshots off) is not in T23R. A5 gives the final list. C1 writes a new task file `test/acceptance/m4/t23r.json` with copies of those tasks and their `answers`. It does not change the M3 file `t23.json`. |
| AM15 | B5, D26 | The row `T20-P1` runs with no recording on. CC7 checks the capture commands (`Page.getLayoutMetrics`, `Page.captureScreenshot`) on each call of a recording tab. A second `start` on a recording tab takes no frame and returns `recording: true` (section 7.2). |
| AM16 | Q7 of 8.2 | B4 makes the key text of a chord read "Meta+V" (the modifiers, then the key in upper case). With no name, the text is "<client> wants to press Meta+V on <site>." The prompt key part of a paste is `<tab>:paste`, so a paste and a `clipboard` `read` are two prompts. |
| AM17 | 9.1, 9.2 | B3 blocks on B2, because both change `CallEntry.action`. The new waves: 6 is CC1, CC2, CC3, CC4, CC6, CC8, B1, B2; 7 is B3, CC5, CC7; 8 is B4; 9 is CC9, CC10, B5; 10 is C1; 11 is C2. |
| AM18 | D10 | A rows file has the name of its draft in lower case: `a6.json` to `a10.json`, `b1.json` to `b5.json`, `cc1.json` to `cc10.json`. `runner.json` sorts last. `gaterun` runs with `--record M4`. |
| AM19 | B5, A2 | B5 adds the pages of the round trip of D39 (`opener.html`, `popup_trip.html`) and the route that answers them. |
| AM20 | C2 | C2 writes the places of the gate records with the status `not run`. The orchestrator writes the values after each gate step, as for #346 of M2.2. A0 checks each M3 name that C1 uses (from the M3 drafts) against the merged M3 code. |
| AM21 | AM1, A1 | One grant serves one `form_fill`. The inner request `secret_site` of a `form_fill` carries the field `form_fill` (the `form_fill` input with each `secret` dropped), and `hashInput` gives such a `secret_site` the hash of that `form_fill`. So an "Allow once" of the site prompt of the first step covers the `form_fill` request too. A1 adds the field to `fields_secret_site`. |
| AM22 | AM1, D12 | `form_fill` goes into `STEP_TOOLS.protected` (`extension/src/checks/pipeline.ts:62-64`). On a tab in "ask each action" mode (an injection or a category, D68 to D70 of M2.2) a `form_fill` asks one time, with the rule `ask_each`, before its first field. The other protected rules do not match a type. Reason: without it, a page with an injection can fill a form with no word of the person. |
| AM23 | AM1, AM2, A1 | Each field of the inner request `form_fill` has an `index` (its place in the input of the client), and each field of its result has the same `index`. The inner request takes 0 fields too: when each field failed in the daemon (for example `secret_not_found`), the daemon sends it with no field, so the result has the page header and `ok: true`. |
| AM24 | D16 | A `value` with a newline goes in through `Input.insertText`, so `form_fill` sends no Enter key and never submits. Decision of 2026-12-04 (#550, AM82): a single-line field, a text or password `<input>`, gets the value with no `\n` and no `\r`, because an `Input.insertText` of `\n` there submits its form (Chrome 158.0.8127.108, the row `CC1-newline` of #408). A `<textarea>` and an editable node keep the newline, through `Input.insertText`. |
| AM25 | AM4, C2 of 8.2 | The panel log gets `CallEntry.file` (the file name, 80 characters at most) for the site cell of `file_upload`. The prompt key part of a `file_upload` is `<tab>:file_upload:<path>`, so two uploads of two files are two prompts. |
| AM26 | D10, AM18 | M3 already gives `gaterun run` the flags `--record <file name>` and `--evidence <folder name>` (`origin/project/13:test/gate/gaterun/main.go:97-98`, from #A3 of M3). So A2 adds only `--only`, and the M4 targets pass `--record M4.md --evidence m4`. A0 checks the flags on the merged code. A named key with a modifier keeps its text ("Shift+Enter"); AM16 changes only a printable key. C1 stages its task file in the folder that `clientrun --cells` reads, because `clientrun` has no flag for a task file; A0 checks this on the merged runner. |
| AM27 | D9, B5 | Each tool issue adds its tool name to `realTools` (`test/investigate/toolsize.go`). B5 (wave 9, after the last tool) changes the M2.2 row `SIZE` (`m22.json`) and the M2.1 row UC32 to the M4 tool counts, with a record line in `test/acceptance/M4.md`, so that G3 passes. |
| AM28 | AM2, AM23 | An error that ends a `form_fill` gives the failure form, with no `fields`. The words "a field after such an end is `not_run`" are gone. |
| AM29 | A1 | The MCP success form needs `tab_id` when it has `page` (`mcp_result.schema.json:90`), except for a `page` block with `downloads` (AM6). The `form_fill` field of a `secret_site` goes in a new `args_secret_site`, because `fields_secret_site` is the result (AM21). The six `page` keys of 7.1 hold, with `headers`. A1 also writes the keys `dev_tools` and `eval_js` into the key table of `docs/DEV_SETUP.md` in wave 2. The contract holds two small pieces of shared logic: the `hashInput` branches and the detector pattern (D6). |
| AM30 | D4, A3 | A3 gives the fallbacks of J3 to J8, and the stop rule of D33 also holds for a refused `write`. J9 does not measure Q9: with the intercept no file panel opens, and the fallback never clicks a control. |
| AM31 | G3 | G3 runs on the remote Mac, the computer of the M3 gates (D13 of M3), because the M3 rows run there. |
| AM32 | A4 | The off helper has two names in `extension/src/cdp.ts`: `session.withDomain(tabId, domain, fn, sessionId?)` inside a call (the enable is on the list of the call, and the disable goes out when `fn` ends, else through the raw path), and `domainOff(tabId, domain, sessionId?)` with no call (B1 at `client_gone` and when a tab leaves the set). `CdpDomain` is `"Runtime" \| "Log" \| "Network"`. Only the call that last turned a domain on turns it off. |
| AM33 | AM28 | The failure form of AM28 is for an error before the first field. A dialog that opens during the fill does not undo the fields before it: the result is `ok: true`, each field before the dialog keeps its result, and each field after it gets `dialog_open`. |
| AM34 | CC1, CC6, CC8, CC10 | CC1 Exit reads "no secret in a result and no value in a log", because `read_page` shows a plain textbox value. The CC1 hops are those of AM1. CC6 puts the instruction in a `data-note` attribute of `m4/script.html` that the script reads, with a plain title, because the detector already scans each title (CC7 of M2.2). The CC8 download of the person is a click of the person in a tab of the person through `uidrive` (as `CC3-user-tab` of M2.2), because `gaterun` has no step that runs code in the worker. CC10 blocks on A10 too. |
| AM35 | A2 | A2 adds to `gaterun`: the references `$repo` (the repository root) and `$bin` (the gate tools folder); the `cdp` check options `enables` and `paired` (each enable has its disable in the same call); a `mode` field on the file check; and the cleanup list `cleanup` (AM12). A tools/list read is a `cmd` step with `test/gate/bin/probe`. A GIF frame count is the result field `frames`, and IMG opens the file. |
| AM36 | A2 | A2 adds the pages `m4/console-frame.html` (the frame of another site of `console.html`) and the mode `upload.html?plain=1` (a visible input). The route `/upload` logs `file.name`, `file.size`, and `file.sha256`. The route `/auth` answers 401 with no `Authorization: Bearer lba-test-token`, and 200 with `Set-Cookie` with the token. |
| AM37 | A1, 7.1 | The result paths of 17.5: `result.fields` (`index`, `ref`, `ok`, `error?`), `result.file` (`name`, `size`), `result.listening`, `result.recording`, `result.path`, `result.frames`, `result.skipped`, `result.dropped`. `page.headers` is `{request: [{name, value}], response: [{name, value}]}` with the names as Chrome gives them. `page.console` and `page.requests` are newest last, and `page.downloads` is newest first, each cut to `max` from the newest. `download_log` in `chrome.storage.session` is an object with one list for each client name, newest first. |
| AM38 | CC2 | CC2 runs live only after the record of INV J9, because a failed chooser intercept can open a real macOS file panel. The wave order holds this (A3 is in wave 4, CC2 in wave 6). |
| AM39 | A2, CC2, CC5, CC7 | The pages of A2 are those of the table "The pages that the rows need" in the notes of the CC drafts (names, titles, controls, and reports), and `m4/files/note.txt` holds the text `LBA-UPLOAD note.txt` and a newline. The reference is `$repo`, not `$pages`. The route `/upload` logs the file under `form` (`form.file.name`, `form.file.size`, `form.file.sha256`), because the `report` match reads `form.<field>` (`test/gate/gaterun/logs.go:233-260`). A2 also adds: a check `windows` (`in: "chrome"`, `count`) from the window list of `uidrive`, so that a file panel fails CC2; the option `require` of the check `cdp` (commands that each `end` line of a key must have), for the capture commands of CC7; and the `has` form `contains` (one item in a list of any length), for the header pairs of CC5. `page.requests` `type` is the CDP resource type (`Fetch`, `XHR`, `Document`, and so on). |

### 9.6 Amendments from the second-pass review (2026-11-29)

The Phase 5.5 review (run `wf_3c1389f5-946`, 11 checks, 81 findings, 63 not refuted) gave these amendments. Section 11 has the list of findings with the draft that each one changes.

| ID | Changes | Text |
|---|---|---|
| AM40 | A1, D13 | A1 adds the six page keys to the Go `pageBlock` (`internal/daemon/result.go:58-68`) with typed entries, and `eachPageString` (`:415`) visits each string of each key, so the mask and the detector run on them. `readSuccess` (`:320-322`) accepts a page with no `tab_id` only when it has `downloads`, and `scanPages` (`:395`) records a hit on such a page with no tab mode. A1 also defines the TypeScript entry types. B1 and B3 lose their "if #A1 did not" parts. |
| AM41 | AM1, AM21, AM23, A1, A6 | A1 owns the one `hashInput` branch of `form_fill`. Both the `secret_site` steps and the `form_fill` request carry the field `form_fill`: the client input, with each field as `{ref, value?, option?}` and no `secret`, `field`, or `index`. The hash of both requests is the hash of `{tool: "form_fill", args: {tab_id, form_fill}}`, so it does not change when the daemon leaves a field out. A secret field of the request is `{index, ref, field, secret}`, with `field` required with `secret`. `quiet_ms` is an optional argument of `form_fill` and `file_upload`. The defaults of `level` and `max` are behavior of the extension, and the fields are optional. `result_record_gif` has a required `page`. The `id` form of `network_read` returns `result.listening` too. A1 puts the eight P1 names in `contractOnly` (`internal/daemon/tools_test.go:28`), and each tool issue moves its name to `allTools`. |
| AM42 | A1, D7 | A1 writes the description of each P1 tool and of each field word for word in `test/investigate/drafts.json`, inside the projection of D7. The tool issues copy these texts. Each tool issue removes its draft from `drafts.json` and adds its name to `realTools` with its switch (`""`, `dev_tools`, or `eval_js`). |
| AM43 | AM10, B1, B2 | B1 adds `network_tabs` and B2 adds `recording_tabs` to `PANEL_KEYS`, because the side panel reads only those keys. |
| AM44 | D18, D28 | `eval_js` returns `secret_visible` while `checkShot` would refuse the tab (a masked node or the history-move rule), because a script can read a secret and return it in a form that the mask does not match. It also maps `unserializableValue`, a value that cannot go by value, and a promise that does not end in 10 seconds (a timer in the handler) to `ok: true` with a fixed text in `page.script`. |
| AM45 | D34, B4 | Copy and cut also return `secret_visible` on a tab with a masked node that is not an `<input>` or a `<textarea>` (for example a contenteditable node), unless the target or the focused node is a plain `<input>` or `<textarea>` with no mask. |
| AM46 | D20, B1 | `Network.enable` carries `maxTotalBufferSize: 0`, `maxResourceBufferSize: 0`, and `maxPostDataSize: 0`, because the list keeps no body. B1 handles `Network.loadingFailed` (`error`, 200 characters at most). Each URL and each header value is cut at 2,000 characters, and a `data:` URL keeps only its scheme and media type, also in `download_log`. The headers merge: `request` gets `request.headers`, `requestWillBeSentExtraInfo.headers`, and `response.requestHeaders`; `response` gets `response.headers` and `responseReceivedExtraInfo.headers`. A pair with the same name (no case) and value shows one time. Each event makes its entry when none exists, so the order of the events does not matter. |
| AM47 | 7.2, B1, B2, CC10 | The state matrix of 7.2 gets these cells. **Each unlink of a tab** (a detach, each `detachAll` reason, a port loss, the retry unlink, `forgetTab` at a close and at a replace) ends the network list through the `onResetTab` hook (`extension/src/cdp.ts:160`). **A tab that leaves the set** ends the recording (`onTabDropped`). **A replaced tab** moves the recording to the new id (`onTabReplaced`). **A navigation to another site** keeps the list, but each entry has the site key of its top frame and a call returns only the entries of the current top site. A frame is not taken while the top site has no allowing answer. **State `user`** (`hand_over`): the list adds no entry while the person has the tab. **A tab of another client** (after `tab_add`): an entry of another client is absent. **`client_gone`** keeps Page scripts on, because the switch is a choice of the person for each client. **An extension reload** clears `chrome.storage.session`, as a Chrome quit. **Stop during a handler**: a handler writes its state before its first CDP command and removes it when it throws, and it writes nothing after its call ended. CC10 gets the rows `CC10-port` and `CC10-leave`. |
| AM48 | D26, D27, B2 | A frame is skipped (and counted in `skipped`) while a dialog is open, for `tab_close`, for a tab with no link, and when the capture throws. A capture never changes the answer of its call. After the capture, the answer gets a new copy of the `cdp` list of the call. The recording has a budget of 40 MB of base64, past which it acts as at the frame cap. The GIF uses no dithering, and B2 measures the encode of 200 frames and records the time in 17.5. Both ops go through `sendWithPrompt`. |
| AM49 | D29, AM37, A10 | `download_log` has one list for each client id (the `client` tag of the host, the daemon pid), not for each client name. Each list is newest first, and `tab_id` and `at` stay in the store only. The state of an entry comes from `chrome.downloads.search` at the hold and after an allow, so a small file that is complete before the hold reads `complete`. `declined` does not change. A port loss removes the lists of the client ids that it ends. A2 adds the reference `$client_<name>` for the client id of a row client. Recorded limit (17.5): a download of the person that the fallback signal ties to an agent tab is in the list of that client. |
| AM50 | A6 | `endForDialog` (`extension/src/dispatch.ts:515-524`) does not end a `form_fill`, as for `act`. A6 states the place of `form_fill` in `ACTION_TOOLS`, `LOSS_TOOLS`, and `BLOCK_TOOLS`. A field-level secret read replaces `takeSecret` for `form_fill`. |
| AM51 | A2, CC5 | The form `expect.contains` is a map from a path to a list of items, each of which must be in the list at that path. The `/auth` cookie is `lba_session=lba-test-token`, and CC5 checks the log field `auth: ok`. A7-control uses the `windows` check. |
| AM52 | Chain blocks | A1 (CC1, CC4 to CC6, CC8 to CC10), A2 (CC1, CC2, CC5), and A4 (CC4, CC5, CC10) get a `## Chain` block. A9 and A10 serve CC10 too. A6 hands on `fields` with `index`. B4 receives the pasteboard text of B3. |
| AM53 | D3, A0 | A0 has the edge `#371` (the epic of P13, outside the board) in its `## Blocked by`, so that `project-orc` sees the block. Its first step still checks that `origin/m3` is in `origin/main`. |
| AM54 | D41, step P, C1 | Step P runs through the real-profile mode of the M3 runner (gate step G-C of M3, `make acceptance-m3-c`), in the cell `claude-sonnet`, with a task file `test/acceptance/m4/p.json` of five tasks (`form_fill`, `console_read`, `network_read`, `record_gif`, and `downloads_list`, with `dev_tools` on). C1 writes `p.json` with `t23r.json`, and its criteria stop at the dry run. C1 stages the full M3 task folder and then puts its file in place of `t23.json` (the cells need `t9-variant`, and the chains need `t8-form`). |
| AM55 | 9.4, Proves | The criteria table gets the rows UC12, UC18, and UC29. The cited IDs in the rows data are `T7-P1` and `T24-P1`. A1 cites no chain claim as an ID. A1 adds one table test of the pipeline over each P1 name in `TOP_TOOLS`: a blocked top site gives `site_blocked` with its source and no CDP command. A9 cites UC12 with a criterion for the site prompt with Page scripts on. |
| AM56 | C2 | C2 also corrects in `docs/DEV_SETUP.md`: the section list at `:3`, `protocol_version` 4 at `:129` and `:479`, the P1 tools in the site prompt list at `:189-191`, the prompts Q5, Q6, Q7, and the `ask_each` of `form_fill` at `:225-229`, the P1 effects of Stop at `:427-429`, and the folder of the recordings (mode 0600, no cleanup). B4 and B5 write their record lines in the part "Changes of earlier rows" of `test/acceptance/M4.md`. |
| AM57 | AM44, AM50 | The `secret_visible` of `eval_js` has the fix "A page script works again after the page changes." in the 17.5 error table. For `unserializableValue`, `page.script` holds the text of Chrome (`NaN`, `-0`, `12n`), so the model sees the value. `form_fill` is in `LOSS_TOOLS` and `BLOCK_TOOLS` and not in `ACTION_TOOLS`, so a download that a page starts on input comes as `download_pending` after the response (spec 17.4, Downloads), not as a `prompt` on it. |
| AM58 | A2, CC5, CC10 | A2 adds the `ui` step `host_term`: a TERM to the one `lba` host child of the scratch Chrome pid, as `cc7_host_pid` of `test/acceptance/m2/cc7.sh:337-351`, for the row `CC10-port`. The route `/auth` logs its result as `form.auth` (`ok`, `missing`, or `wrong`), because the `report` match reads only `host`, the query keys, and `form.<field>`. |
| AM59 | AM54, step P | The real-profile mode of the M3 runner starts `lba mcp --client-name m3c-<cell>` with no other flag, so `lba` reads the config of the person. For step P the person adds `dev_tools = true` to `~/.config/lba/config` before the step and removes it after. The record has both times. A0 checks on the merged M3 runner that `clientrun --test T8 --real-profile` reads the task ids `p-*` with no clash with `t8.json`, and that both staged folders load. `form_fill` and `file_upload` have no `quiet_ms` field for the client, because the full list with each switch on projects to 2,959 tokens, 41 under the budget (A1); `forward` adds it to the inner request. |
| AM60 | D1, D3, A0 | The branch `m4` exists from the filing: `main` at a672bd5 plus the plan files, as `origin/m3` was for M3, so the links of the issues work. After the merge of `m3` into `main`, the first step of A0 merges `main` into `m4` (the plan files are new files, so the merge has no conflict). No M4 code starts before that merge (D3). |

### 9.7 Amendments from the second run of the review (2026-11-29)

The second run (`wf_c0e53e85-3d4`, Checks 1, 3, 6, 7, 8, and 11 on the fixed drafts) found 34 defects, and 28 were not refuted (6 blockers). Section 11 has the outcome.

| ID | Changes | Text |
|---|---|---|
| AM61 | AM54, AM59, step P, C1, A0 | The real-profile mode of the M3 runner (M3 draft C1, rules 1 and 4) starts only tasks with a page under `test/pages/m3/t8/`, and it clicks no prompt. C1 makes two changes to `clientrun` after the merge of M3, as an exception to "C1 changes no runner": `--real-profile` accepts each page under `test/pages/`, and the `tools.json` helper gets the flag `--dev-tools` when the run needs it. The person declines the download prompt of `p-downloads` by hand. The command of P is the one of C1 part P (`clientrun grid --test T8 --real-profile --runs 1 --cells "$P/cells.json" --cell claude-sonnet --task p-... --bin test/gate/bin --out "$LBA_GATE_OUT"`, after `make build gate-lba`), not `make acceptance-m3-c`. The steps of the person: the config line `dev_tools = true` before and after (AM59), and the release steps of G-C of M3 (build, `./lba register`, Reload of the extension card, a restart of Chrome). A0 checks `--real-profile` on the merged runner, with a staged dry run of the P folder. |
| AM62 | AM49 | A port loss keeps the lists of `download_log`, as a worker start does, because a live daemon comes back under the same id. A list goes when `droppedExits` (`extension/src/store.ts:912-923`) drops the record of its client id. A download held across the loss gets its answered state. |
| AM63 | AM47, B1, B2 | A port loss (each `teardown` reason) ends each recording and its `recording_tabs` entry. The `client_gone` hook of B2 deletes each recording whose `client` is the gone client id, and reads no tab set. The site of the network list comes from `topSite(tabId)` at the first call and from each top-session `Page.frameNavigated` with no `parentId`. A top-frame `Document` request takes the site key of its own URL and of each redirect URL. After a retry unlink during the first `Network.enable`, the handler writes the list again. |
| AM64 | AM41, AM42, A1, A6, A7, B1 to B3 | Each P1 field has its description in `drafts.json` (also `network_read.id`, `record_gif.op`, and `clipboard.op`), and the B drafts copy the texts of `drafts.json` with no other text. `value` of `form_fill` has `minLength: 1`. The `path` of `file_upload` has 1 to 1,024 characters and no NUL byte. `loadDrafts` (`test/investigate/toolsize.go:273-300`) reads each item as `{switch, tool}` and sizes only `tool`. The optional page entry keys (`url` of console, `error` of a request, `path` of a download) have `omitempty`. A failed field of `form_fill` is `{index, ref, ok: false, error: {code, message}}` in both layers. `clipboardVariants` has `common: ["tab_id", "op"]`, and a `read` returns `result.ok` too. |
| AM65 | CC3, CC5, CC6, A2, B5, C2 | An audit `end` line has `source` only after a prompt (`internal/daemon/loop.go:183-186`), so the audit checks of CC3 and CC6 do not match `source`. The CC5 report check reads `form.auth`. The record form of A2 has the parts G1, G2, IMG, G3, and SIZE (status `not run`) beside INV, and B5 writes into G1. G1 runs no `SIZE` row: step SIZE proves UC17, and the M2.2 row `SIZE` runs in G3. |
| AM66 | Registry UC13, UC15, UC20, UC26 | Check 7 amends four rows (2026-11-29). UC13: `record_gif` takes no frame while `screenshot` would return `secret_visible`, and counts it in `skipped` (D28); `eval_js` returns `secret_visible` (AM44). UC15: `Runtime` and `Log` are off after the call, also after the time limit, and `Network` stays on for a listening tab until an end of D20. UC26: Stop and the kill switch end a recording and a network list, and a `console_read` holds no domain after its call (D19). UC20 (criterion of 9.4): the M1, M2.1, and M2.2 gate targets and the M3 rows (`make acceptance-m3-rows`) pass on the M4 code. |
### 9.8 Amendments from the review of the intake drafts (2026-12-03)

The Phase 5.5 review of the drafts D1 to D10 and of the edits of #423 and #424 (section 11.2) gave these amendments. They are in the filed bodies, and `docs/M4_ISSUE_DRAFTS.md` has the filed text of D1 to D10. The finding ids (F01 to F39) are those of section 11.2.

| ID | Changes | Text |
|---|---|---|
| AM67 | D1 (#464) | The window has its own prompt painter, and the button row moves into the answer area inside its build: a paint with the same key changes neither part, and a build with no record empties the answer area (unit cases a to c). `D1-zoom-window` is in each run of the issue: it guards the Goal, and it goes only if step 1 shows that the zoom chord does not zoom the prompt window. (F02, F21) |
| AM68 | D3 (#467) | The `cancel` goes only when the cause of the end of the call is `context.Canceled` and `d.ctx` lives, so the end of stdin (`io.EOF`) sends none. `forwardCancel` puts the control on the queue of the link with no pending entry and no wait, and the answer is dropped with no log line. The send of a loop key runs on a ctx of its own, which `leave` cancels when the last call of the key leaves, so a cancel also frees the tab after an allow (UC33). The contract list adds `TestControlNamesMatchSchema`, `schema/README.md`, a row of the 17.5 migration table, and `isControl` of `test/fakeext`. The criteria add `go test ./cmd/lba/` and the diff of `internal/host` against the base. (F18, F24, F35, F36) |
| AM69 | D4 (#468) | Done of a `hand_over` of kind `request` also sets `captcha_done` when the stored tree shows a sign at Done. `CC6-closed` takes the event from the read after its navigate, as `CC6-auto`. `CC6-turnstile` and `CC6-recaptcha` keep their steps, because their `within_ms` check is the two-second proof of T21. The README lines of the report `render` and of `captcha-late.html`. (F19, F20, F31) |
| AM70 | D5 (#462) | `isNew` counts an absent or unparsable `startTime` as new (the fake items have none). The tap kind `download_created` also goes into the table of tap kinds of `test/gate/README.md`. (F31, F38) |
| AM71 | D6 (#470), D7 (#471), D9 (#476) | The replays and the recipe checks read the M3 step folders on any computer that has them, with `E` set to the M3 evidence folder, and not only on the remote Mac. The M3 measure ids read "UC<n> of M3". (F09, F16) |
| AM72 | D7 (#471) | The frame of a clicked ref comes from `page.items` and from `page.matches`. The corrected M3 values go as one dated line into `test/acceptance/M4.md`, and D7 writes the part HARN there, so D7 is blocked by A2 (#399) and moves to wave 4. (F15, F28, F34) |
| AM73 | D8 (#472) | An exit 0 with no lock counts as a hand-off, so it gets no second start. The criterion names no gate step. (F17, F30) |
| AM74 | D9 (#476) | Three decisions (`host2-model`, `host2-provider-model`, `host2-cell`) in place of one placeholder, in the decisions comment of the epic. The tools and the display hold before the live steps. A second void of the served check ends the step. The conditions 2 and 3 of G-B are checked before the verdict, the verdict compares only the tasks with a run of record in both cells, and it reads "not decided" when a planned run has none after one resume. The rows print `timed_out`. HARD on the M4 code is not the HARD of G-B. The diff check runs against the base. (F12, F13, F14, F16, F25, F29) |
| AM75 | D10 (#521) | The criteria of #403 hold as they are, because this issue changes no generation. HOST2 runs HARD on the M4 code. #466 changes another row of `b2.json`. (F23, F29) |
| AM76 | 9.3, 9.4 | Gate step HARN for UC36, UC37, and UC38. The `Proved by` of each new row names its rows, because the G3 records hold M2.1 and M2.2 rows with the same ids. UC22 also names A7 (#404) and B3 (#416), the `m3-finding` tool issues. (F07, F15, F27) |
| AM77 | B5 (#422) | Its `Proves` line names "the M2.1 row `g1_uc32`" in place of "UC32", which is now an M4 id. Wording only. (F09) |
| AM78 | C2 (#424) | Its docs lists name `d1.json` to `d5.json`, `d10.json`, and `captcha-late.html`, and its `CLAUDE.md` lines name #462 and #466 too. (F31) |
| AM79 | Epic #425 | "Out of scope" lists the six deferred M2.1 features that #402 deferred again, and the other items of section 4.1 with no issue. UC17 drops the tag `TBD-2`. (F08, F11) |

### 9.9 Amendments from the decisions on found issues (2026-12-04)

A review of a merged PR, or the work of an issue, found an issue whose fix changes a decision, and the person, or the orchestrator on the standing authority of the person, decided it. An amendment changes the decision that it names, and the first text of that decision stays in its table (9.5). Spec 17.5 states the amended rule.

| ID | Changes | Text |
|---|---|---|
| AM80 | AM44 (#544) | `eval_js` also returns `secret_visible` from a `type_secret` until the next commit of the top frame that is no history move, also after its masked node ended, because the value can stay in the page after the field leaves the tree (a one-page app that keeps the value) or while the page hides it (`display: none`). The flag `secret_in_page` of the document goes in `DOCUMENT_FLAGS` and `TEARDOWN_KEPT` (`extension/src/tab_safety.ts`), and the history move of ruling R7, rule 4, refuses on the way back. `screenshot` and `record_gif` keep the rule of `checkShot`, because a hidden field shows nothing. The texts of AM57 do not change. The review of the PR for #406 found the issue, and the person chose option A of #544 on 2026-12-04. |
| AM81 | D16, AM1 (#546); D48 of M2.2 | `act` `type_secret` and a secret field of `form_fill` put the value in with one `Input.insertText` of the whole value, after `DOM.focus` (for `form_fill`, after the select-all), and send no key event for its characters. So the page gets one `input` event with the whole value and never holds a prefix of it, which the mask of the whole value (ruling R7, rule 2) would miss: a page that logs or sends a field on each `input` showed each prefix to `console_read` (the row `A8-secret` of #405), and could show it to `network_read`, `read_page`, and `page_text`. `secretFill` (`extension/src/tools/act.ts`) is the one fill of both tools. Plain `act` `type` keeps one key press for each character. The row `CC4-mask` adds a `no_text` check of the first 6 characters of the secret, and the rows `CC5-once` and `CC5-attempts` count one `input` event for each fill (`test/acceptance/M4.md`, "Changes of earlier rows"). The investigation of #405 found the issue, and the orchestrator chose option B of #546 on 2026-12-04, on the standing authority of the person. |
| AM82 | AM24 (#550) | Into a single-line field, a text or password `<input>` (the kind `input` of the field check), `form_fill` and `act` `type_secret` drop each `\n` and `\r` of the text before the input: for a `value` of `form_fill`, on the key path and in the one `Input.insertText` of a text over 200 code points, and for a secret, in its one `Input.insertText` (AM81). The 200 code points count the text after the drop. The value sanitization of an `<input>` drops line breaks anyway (HTML, from general knowledge). A `<textarea>` and an editable node keep each newline, through `Input.insertText`. Plain `act` `type` keeps Enter for a newline, under the protected step of a newline (spec 17.4, **Protected actions**, items 9 and 10). Reason: on Chrome 158.0.8127.108 an `Input.insertText` of `\n` into a focused `<input type="text">` submits its form (verified live in the row `CC1-newline` of #408). The live run of the rows of #408 found the issue, and the orchestrator chose option A of #550 on 2026-12-04, on the standing authority of the person. |
| AM83 | AM44, AM80 (#548) | `eval_js` also returns `secret_visible`, with the same texts, while another tab of the set of the same client has a mask (a masked node, or the history move of ruling R7, rule 4) or the flag `secret_in_page`, and the top site of that tab is the top site of the called tab. Reason: a script reaches each document of its origin that Chrome links to its page, through `window.opener` or the handle that `window.open` returned, so a script in the opener of a login tab can read the secret there and return it in a form that the mask does not match (`btoa(...)`). The extension does not know which tabs Chrome links, so the rule reads each tab of the set on the same site, and no tab of another client. A called tab whose top URL has no site key counts as on the site of each such tab (the safe side). `checkScript` (`extension/src/secrets.ts`) holds the rule in each of the two checks of the handler. The gate row `A9-secret-popup` (`test/acceptance/m4/rows/a9.json`, on `m4/login-opener.html`) checks it live. Spec 17.5, **`eval_js`**, item 4, states the rule, and its **Recorded limits**, item 7, has the limits. The correctness review of PR #547 (#544) found the issue, and the orchestrator chose the fix of #548 on 2026-12-04, on the standing authority of the person; the alternative, a recorded limit with no fix, was not chosen. |
| AM84 | AM61, 9.3 row P (#423) | The command of step P has the flag `--dev-tools` of `clientrun` after `--real-profile`, and a `--resume` of its grid has it too. Reason: the real-profile mode starts `lba mcp` with no flag (AM59), so the `lba` of the run reads `dev_tools = true` from the config of the person, but the `tools/list` helper of `clientrun` (AM61) starts its own `lba mcp` in a temporary root with no such config. With `--dev-tools` the helper starts it with `--dev-tools` (`test/gate/clientrun/tools.go`), so the tool list of the run folder (`tools.json`) has `console_read`, `network_read`, and `record_gif`, as the run has, and the `NEEDS` lines and the cause `missing_action` match the run. Without the flag the dry run of P prints `NEEDS p-console missing=console_read`, `NEEDS p-network missing=network_read`, and `NEEDS p-gif missing=record_gif`. The flag needs `--real-profile`, and the list file of the grid keeps `dev_tools`, so a resume with another value fails. The same PR made rule 4 of the real-profile mode stricter than the text of AM61 ("accepts each page under `test/pages/`"): `realPage` (`test/gate/clientrun/real.go`) also refuses the page of a task whose file names a host other than 127.0.0.1 and localhost (`foreignHost`, which fails closed), because some pages under `test/pages/` load scripts or frames of other hosts into the real profile. #423 added the flag (PR #561, 2026-12-04), and the part P of `test/acceptance/M4.md`, item 7, has the command of record. #424 writes it into row P of 9.3 on 2026-12-04; the text of AM61 stays as it was. |
| AM85 | D32, D33 (#528) | `clipboard` `read` does not run `navigator.clipboard.readText` in the page. After the allow of the prompt of D32, the worker opens one MV3 offscreen document of the extension (`extension/offscreen.html`, reason `CLIPBOARD`) with the permission `clipboardRead`. The document pastes into a textarea of its own and replies `{ok, text}` (`extension/src/offscreen.ts`), and the worker serializes the reads, closes a leftover document first, and closes the document after each read (`extension/src/clipboard_read.ts`). The read sends no CDP command of its own and no focus emulation. A reply with `ok: false` gives `clipboard_denied`, and a failed create or send gives `cdp_error` with the fix to call again. The prompt with the rule `clipboard_read`, the decline, and the limit of 20,000 characters of D32 do not change, and `write` keeps D31. `extension/manifest.json` adds the permissions `clipboardRead` and `offscreen`, the fallback of D33, so the permission list of rule R8 and the check of T17 change (`extension/test/manifest.test.ts` pins the list). The offscreen document is a page of the extension, not of the web page: it adds no node and no script to the page, and it is no web accessible resource. Reason: the stop rule of D33 fired at INV J2 (#400, 2026-12-03): in an agent window behind another window, `readText()` gave no reply in 5,000 ms, and Chrome showed its own prompt. J11 of #416 measured the offscreen read on 2026-12-04 (verified, Chrome 158.0.8127.108): two reads with `ok: true` and no prompt, and with no `clipboardRead` a control run gave `ok: false`. That `chrome.offscreen` needs the permission `offscreen` is from general knowledge, not tested. Spec 17.5, **`clipboard`**, items 2 and 3, states the rule, and **Investigation records** has J11. #528 asked the person, and the person chose option 1 on 2026-12-04 (https://github.com/cleotev/browser_agent/issues/528#issuecomment-7403655137). #416 built it (PR #537). |
| AM86 | D23 (#554) | After the allow, a `ref` of a control that is not a file input first gets the file input that the control stands for, from one `DOMSnapshot.captureSnapshot` in the session of its node (`fileInputOf`, `extension/src/target.ts`). Three rules, in this order: (1) a `<label>` with a `for` that is not empty stands only for the first element with that id in its tree, when that element is a file input, and this rule alone decides for such a label; (2) the file inputs inside the control, also inside its shadow roots; (3) the file inputs whose form is the form of the control. A disabled input, and an input under a disabled `<fieldset>`, do not count. One input gets `DOM.setFileInputFiles`, as an input ref does, with no click and no intercept, so it works in a tab that is not shown. None, or two or more, keep the click and the intercept of D23. When that click opens no chooser and `chrome.tabs.get` gives `active: false` for the tab, the `bad_args` has the fix "The tab is not shown, so Chrome opened no file chooser. Ask the user to show the tab, or use hand_over.", and the message stays. LBA never selects a tab of the person (option B of #554 is rejected). The prompt of D25 comes first on each path. Reason: the live rows of #404 on 2026-12-04 found that the click of a button over a hidden file input opened no file chooser in the tab of `tab_open`, which was not shown, so the call returned `bad_args`, and the hidden input had no ref. In the live rows of #554 that failure did not come back, and its cause is not measured. The rows `A7-control` (the found input, no click, in a tab that is not shown), `A7-hidden`, and `A7-chooser` (`test/acceptance/m4/rows/a7.json`) check it live. Spec 17.5, **`file_upload`**, item 4, and **End and failure rules**, item 2 (3), state the rule, and **Recorded limits**, item 9, has the limits. The orchestrator chose option C of #554, with option A as its fallback, on 2026-12-04, on the standing authority of the person. #554 built it (PR #565). |

## 11. Phase 5.5 outcome (2026-11-29)

`docs/M4_REVIEW_NOTES.md` has each finding and the artifact of each check: the wire trace of each P1 tool (Check 1), the reference checklist (Check 2), the closure table (Check 3), the implications of each scope decision (Check 5), the state matrix and the seam grep (Check 6), the UC trace (Check 7), the hop table of each chain claim (Check 8), and the overlap list (Check 10).

| Check | Findings | Not refuted | Blockers | Answer |
|---|---|---|---|---|
| 1 Wire trace | 9 | 9 | 3 | AM40, AM41, AM46, AM48, AM49 |
| 2 Reference checklist | 11 | 6 | 0 | AM44, AM46, AM48 |
| 3 Closure | 13 | 13 | 3 | AM40 to AM43, AM49, AM51, AM54, AM56 |
| 4 Usability | 4 | 2 | 0 | AM42, AM56 |
| 5 Second-order effects | 7 | 5 | 0 | AM44, AM45, AM48, AM49 |
| 6 State transitions | 9 | 8 | 0 | AM47, AM49 |
| 7 Use-case coverage | 10 | 4 | 0 | AM55, and two text fixes (CC1 Out, plan 2.7) |
| 8 Chain conduction | 10 | 10 | 3 | AM40, AM41, AM48, AM50, AM52 |
| 9 Library edges | 0 | 0 | 0 | Does not apply: one repository. |
| 10 File overlap | 1 | 1 | 0 | AM53 (the edge to #371) |
| 11 Criteria coverage | 7 | 5 | 2 | AM54, AM55, and the rows P and T23R of 9.3 |

Check 5, the second-order effects: the person gave the planner full authority on 2026-11-25, so the planner confirmed each implication. The implications that no issue handled became AM44, AM45, AM48, and AM49. Part 2 of the review notes lists the others for the person to read on the sign-off page.

### 11.1 Second run (2026-11-29)

The fixes changed many drafts, so the rule "Corrections re-enter the checks" applied. The second run had Checks 6, 7, and 11 (the minimum of the rule) and Checks 1, 3, and 8 (the checks with blockers in the first run).

| Check | Findings | Not refuted | Blockers | Answer |
|---|---|---|---|---|
| 1 Wire trace | 10 | 7 | 0 | AM64 |
| 3 Closure | 7 | 5 | 1 | AM61, AM64, AM65 |
| 6 State transitions | 7 | 5 | 0 | AM62, AM63 |
| 7 Use-case coverage | 4 | 2 | 0 | AM66, and a retag of the row NR-list |
| 8 Chain conduction | 7 | 4 | 3 | AM65 (the audit `source`, `form.auth`), and the Chain blocks of A1 and A6 |
| 11 Criteria coverage | 7 | 5 | 2 | AM61, AM65, AM66, and the Proves lines |

The count of findings went from 63 to 28, and each blocker of the second run came from a fix of the first run or from the M3 real-profile mode, which exists only as an M3 draft. The planner did not run a third pass: the person approves the post-review state on the sign-off page (Phase 7), and A0 checks the M3 names on the merged code before any M4 code starts.

### 11.2 The review of the intake drafts (2026-12-03)

The rule "Corrections re-enter the checks" applied to the ten drafts of #402 and to the edits of #423 and #424 that Q5 and Q7 call for. The `Workflow` tool was not available to the planning agent, so five plain subagents ran the checks, each with only its check text, the drafts, the issue bodies, and the code (`main` at b3b6a67), and a sixth subagent tried to refute each finding. The planner ran Check 10: no other board is live (P13 is closed, and P15 has no orchestrator state), so no overlap counts. Checks 2 and 4 did not run (the minimum of the rule is Checks 6, 7, and 11, with the checks that the drafts touch), and Check 9 does not apply (one repository).

| Check | Findings | Not refuted | Blockers (not refuted) | Answer |
|---|---|---|---|---|
| 6 State transitions | 7 | 6 | 0 | AM67, AM68, AM69, AM74, AM75 |
| 7 Use-case coverage | 10 | 6 | 0 | AM67, AM71, AM76, AM77, AM79 |
| 11 Criteria coverage | 10 | 7 | 1 (the HOST2 command could not run) | AM71, AM73, AM74, AM76, AM77 |
| 1 and 8 Wire trace and chain conduction | 8 | 6 | 1 (D7 missed the frame of a `find` ref) | AM68, AM70, AM72, AM75 |
| 3 and 5 Closure and second-order effects | 18 | 13 | 0 | AM67 to AM75, AM78 |

After the merge of the duplicates: 39 findings (F01 to F39), 29 not refuted, 10 refuted. The refuted ones: F03 (D5 keeps its stop when step 1 rules the cause out), F04 (D1 keeps its stop when only the side panel gives the layout of G-C), F05 (the `uc` of a row: the dry run enforces it), F06 (a time input: one list drives date and time), F10 (the texts of UC31, UC33, UC34, UC36, UC21, and UC23: UC33 holds through AM68, and the new criteria rows are precise), F22 (a state table in the epic), F26 (a run-of-record check in part P of #423: beyond Q7), F32 (a named part for the records of step 1), F37 (a chain claim for D3: one issue owns each hop), and F39 (the cut of `endpoint_error`). No finding needed the person: none of the 29 changes a decision of this plan, a use case, a chain claim, or a criterion of an existing issue beyond Q1 to Q7. AM77 changes only the wording of the `Proves` line of #422. No second run: the six subagents of the budget were used, and the person approves the post-review state on sign-off page v2 (section 13).

## 12. Filed on GitHub (2026-11-29)

The epic is #425. The board P14 has the epic and the 28 issues, each a sub-issue of #425 in wave order, with the Priority P0 (A0 to A5), P1, or P2 (C1, C2). #397 (A0) and #402 (A5) have the label `size:trivial`. The waves of section 9.2 are those of the filed `## Blocked by` sections. No issue has a `{{decision:...}}` marker, so the epic has no decisions comment.

| Draft | Issue |
|---|---|
| A0 | #397 |
| A1 | #398 |
| A2 | #399 |
| A3 | #400 |
| A4 | #401 |
| A5 | #402 |
| A6 | #403 |
| A7 | #404 |
| A8 | #405 |
| A9 | #406 |
| A10 | #407 |
| CC1 | #408 |
| CC2 | #409 |
| CC3 | #410 |
| CC4 | #411 |
| CC6 | #412 |
| CC8 | #413 |
| B1 | #414 |
| B2 | #415 |
| B3 | #416 |
| CC5 | #417 |
| CC7 | #418 |
| B4 | #419 |
| CC9 | #420 |
| CC10 | #421 |
| B5 | #422 |
| C1 | #423 |
| C2 | #424 |

Filed on 2026-12-03 (the intake #402, after the answer of the person and the review of section 11.2):

| Draft | Issue | Wave | Priority |
|---|---|---|---|
| D1 | #464 (an edit of the finding) | 4 | P1 |
| D2 | #466 (an edit of the finding) | 5 | P1 |
| D3 | #467 (an edit of the finding) | 4 | P1 |
| D4 | #468 (an edit of the finding) | 4 | P1 |
| D5 | #462 (an edit of the finding) | 5 | P1 |
| D6 | #470 (an edit of the finding) | 2 | P0 |
| D7 | #471 (an edit of the finding) | 4 | P1 |
| D8 | #472 (an edit of the finding) | 2 | P0 |
| D9 | #476 (an edit of the finding; `size:trivial`) | 4 | P1 |
| D10 | #521 (new) | 4 | P1 |

Each is on the board P14 with the status `Todo`, a sub-issue of #425, and assigned to the person. Each edited finding keeps its labels and has its first body as a comment. #469 is closed as not planned (Q1), with a comment. #423 and #424 have the edits of Q1, Q5, and Q7 (and #424 the docs and the `## Blocked by` of the ten). #422 has the wording of AM77. The epic has UC31 to UC40, the new criteria rows, HARN and HOST2, the waves, and the decisions comment of HOST2 (https://github.com/cleotev/browser_agent/issues/425#issuecomment-7394202926). The filing record is the pull request of `issue/402-filing` into `project/14`.

## 13. Sign-off (Phase 7)

Sign-off page v1: https://claude.ai/artifact/SVhKw4jFUtUHerQYp2CP9T, posted on #425 on 2026-11-29. The person approved it in words on 2026-11-30, with each recommendation of Q1 to Q7. The `<!-- plan-approved -->` comment is on #425 (https://github.com/cleotev/browser_agent/issues/425#issuecomment-7287406899), with `merge_policy: auto`. The next step is `/project-orc 14 --merge-rollup` with the base override `browser_agent=m4`, after `m3` merges into `main` (D3).

Sign-off page v2: https://claude.ai/artifact/WWJyp6boAJ1WrqMbmw82Xw, posted on #425 on 2026-12-03 (https://github.com/cleotev/browser_agent/issues/425#issuecomment-7394357733). It is a new artifact, because the planning agent could not publish to the artifact of v1. It shows the filed state after the intake #402 (sections 4, 9.8, 11.2, and 12) and asks the person Q1 to Q4: approve v2, name the second hosted model of HOST2 (the three decisions of #476), accept the two stops of #464 and #462, and leave part P of #423 with no run-of-record check. The orchestrator starts none of the ten intake issues before the person approves v2 and a new `<!-- plan-approved -->` comment is on #425.

## 10. Next steps

1. The issue drafts in `docs/M4_ISSUE_DRAFTS.md`.
2. Phase 5.5: the second-pass review.
