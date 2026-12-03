# M3 research notes

Date: 2026-11-24. Source: the research workflow of `/project-plan` (six finders and one synthesis, read only, on `main` at 7361cbb and `origin/project/12` at a5db438). This file is the synthesis. It holds the contradictions between the finders, the open questions, and the change for each repository. `docs/M3_PROJECT_PLAN.md`, section 4, has the decision for each question.

No live run was made. Each client fact and each model fact is from a code read or a document read, unless the line says "measured".

Caution: `/Volumes/cleo/playwrite/proxy/audit.jsonl` holds calls on real signed-in sites. Do not copy it and do not share it.

```
RECONCILED PICTURE FOR LBA M3 (T8, T9, T23; Hermes and Claude Code; local Qwen and one hosted model; 2x2 grid)

Basis: the six lens notes. I re-opened sources for only one spot check (spec line numbers, the loop key, `AuditPath`, on `main` and `origin/project/12`). Everything else is the lenses' own evidence, not re-verified. No live run was made.

Refs: `main` = 7361cbb. Local `m2.2` = f757dc0 (spec byte-identical to main; adds docs/M2.2_*.md only). `origin/project/12` = a5db438 (M2.2 code, spec 17.4, gaterun, m22 pages).

## 1. Contradictions between lenses

Substantive (each changes a plan decision):

C1. Is the Hermes rig broken, or was it looked at from the wrong machine?
- clients: "NOT runnable as it stands"; venv and wrappers point at /Users/cleo, `which hermes` not found, nothing on 127.0.0.1:8000 (/Volumes/cleo/hermes/venv/bin/hermes line 1; run_hermes.sh; chat.sh). prior-harness says the same ("will not run as-is", run_hermes.sh:8, chat.sh:7-13).
- models: /Volumes/cleo is an SMB mount of another Mac's home (`mount` output; /Volumes/cleo/.omlx/settings.json). There /Users/cleo exists, oMLX is bound to 127.0.0.1:8000 on that Mac and was active 2026-11-24 10:08, and `hermes` is an alias plus a wrapper (/Volumes/cleo/.zshrc:5, /Volumes/cleo/.local/bin/hermes).
- So "not runnable" and "no model server" describe this Mac only. The lenses also disagree inside this point on whether `hermes` is on PATH on the remote Mac (models says "not on PATH" and "wrapper in ~/.local/bin" in one sentence).

C2. Does Hermes send an MCP progress token?
- clients: yes by code reading: tools/mcp_tool_handlers.py:620-623, 876-896; gateway/run_turn_runner.py:529-531 ("ALWAYS attached"); feature commit 60affe7fe2 of 2026-10-20.
- spec-m3-obligations: no: "Hermes sends no progress token (code read)", BROWSER_AGENT_SPEC.md:116 (main), origin/project/12 spec:1337, docs/M2.2_PROJECT_PLAN.md:181 (D9).
- Neither side has a live measurement. The M2.2 design (join plus kept answer covers the Hermes retry, D9) rests on the "no" side.

C3. Does Hermes drop an MCP tool whose name a built-in toolset owns?
- clients: no collision possible in checkout ae2a81c: tools are registered as `mcp__<server>__<tool>` and the ownership check runs on the prefixed name (tools/mcp_tool_schema.py:155-184, 232-240; tools/mcp_tool_registration.py:296-305, 361-386); the built-in browser toolset now owns browser_exec, browser_cdp, browser_dialog, browser_vault (toolsets.py:11-37, 106-110).
- prior-harness: `--prefix pw_` was "needed only because Hermes drops MCP tools whose names its built-in browser toolset owns: browser_navigate, browser_click, browser_snapshot, browser_type" (/Volumes/cleo/playwrite/PROXY_TEST.md:202). spec-m3-obligations repeats it as a spec obligation (BROWSER_AGENT_SPEC.md:313 main, :314 branch; "must be checked ... in M3").
- The measured side is from an unrecorded older Hermes revision; the code-read side is unrun.

C4. Is "downloads" in T23 a missing action in M3, or doable?
- spec-m3-obligations: files, clipboard, and downloads map to P1 tools of M4 and "are expected to fail in M3 with the cause 'missing action'" (BROWSER_AGENT_SPEC.md P1 list; docs/M2.2_PROJECT_PLAN.md:137).
- lba-tools-audit and test-bed: on origin/project/12 a download is paused, asks the person, and the result carries `download: allowed|declined` (origin/project/12:extension/src/downloads.ts; spec 17.4 Downloads items 4-5); a page with five download link forms exists (test/pages/m22/download; origin/project/12:test/README.md:325-406). Only `downloads_list` is M4.
- lba-tools-audit also contradicts itself: its category table lists downloads under "Need M4" while its downloads finding says the branch has a path.

C5. Which Qwen build did the earlier Hermes runs use?
- clients: "The earlier local runs used Qwen3.8-27B-MLX-4bit (home-eager) and -8bit (home-prompted)" (from the two config.yaml `model:` blocks).
- prior-harness: the Hermes runs used 4bit (/Volumes/cleo/playwrite/proxy/RESULTS.md:160, 164). models: home-prompted "now has" 8bit, and the spec and stand-in results name 4bit (/Volumes/cleo/hermes/home-prompted/config.yaml:3; BROWSER_AGENT_SPEC.md:6).
- The 10-of-10 deferred number came from home-prompted, so the baseline for "compare line by line" is at stake.

C6. Is /Volumes/cleo/hermes/REPORT.md the `REPORT.md` the spec cites?
- prior-harness states it as fact ("the file the LBA CLAUDE.md says is missing").
- models: "probably ... not confirmed", the spec gives no path.

C7. What is the loop key?
- spec-m3-obligations: client, tab id, tool, canonical JSON of the arguments (BROWSER_AGENT_SPEC.md:846).
- lba-tools-audit and test-bed: sha256(tool + NUL + canonical args), per daemon (main internal/daemon/loop.go:217-219).
- Spot check: the code comment above `loopKey` says the spec key also has client and tab id, one daemon serves one client, and the tab id is inside the arguments. So the two agree only while one daemon serves one client. clients' gateway finding (one `lba mcp` can outlive a Hermes run and serve the next from the same HERMES_HOME; gateway_client.py:357-361) means counts can carry across runs.

C8. Can one malformed shape reach LBA four times from both clients (T9)?
- clients: Hermes blocks an undeclared argument name before the call (tools/arg_validation.py:69-99), and in deferred mode also blocks missing required fields and wrong types (tools/tool_search_validation.py:74-99); missing-required in eager mode is the likely path through Hermes.
- clients and prior-harness: Claude Code blocks a missing argument and lets a wrong type through (/Volumes/cleo/playwrite/PROXY_TEST.md:274).
- lba-tools-audit: writes the T9 signature as if the call arrives (bad_args x3, then repeated_failure).
- Net: the Hermes-passable shape (missing argument, eager) is the one Claude Code blocks; the Claude Code-passable shape (wrong type) is blocked by Hermes in deferred mode and unconfirmed in eager mode. No lens shows a shape that passes both.

Citation-level (do not cite these lines in the plan without re-checking):

C9. Spec line numbers on main. test-bed gives T8/T9 at :249-250, T23 at :268, M3 at :486, M4 at :487. spec-m3-obligations and models give T8 :251, T9 :252, T23 :267, M3 :488, M4 :489, and say :486 is the M2.2 test list. Spot check on main: T8 251, T9 252, T23 267, T25 269, pass bars 271 (test-bed's 268 is the branch line).
C10. P1 tool list line: lba-tools-audit main :100 / branch :101; spec-m3-obligations :102. Spot check: 100 / 101.
C11. Repeat-calls and join-window lines: prior-harness :115 main / :116 branch; clients "line 116, both branches"; spec-m3-obligations puts the join window at :117 / :118 and a progress note at :116 main. Spot check: repeat calls 115 / 116, join window 117 / 118.
C12. Tool count behind the 1,621 / 1,725 record: lba-tools-audit and spec-m3-obligations say 11 tools off, 12 on (BROWSER_AGENT_SPEC.md:1246); test-bed says "12 tools" for the pair (test/README.md:706).
C13. `AuditPath` line: lba-tools-audit "both refs: internal/paths/paths.go:88"; test-bed origin/project/12 :107-108. Spot check: main 88, branch 107-108. The same lens cites "both refs" for loop.go:188-191 and 206-208, while test-bed gives branch breakLoop at :213-243.
C14. Tool table rows: clients main tools.go:84-171, branch 85-193; lba-tools-audit main 83-182, branch 84-194.

Tensions inside the spec and plans that the lenses surfaced (not lens against lens):
- T25 with real clients: spec section 13 gives M3 only T8, T9, T23; docs/M2.2_PROJECT_PLAN.md:138 (UC-D2) and D83 assign it to M3.
- Deferred feature list: docs/M2.1_PROJECT_PLAN.md:357 (link URLs, target echo, snapshot diff, network-idle wait) against docs/M2.1_REVIEW_NOTES.md:1187-1189 (link URL, target echo, wait until gone or hidden, region screenshot).
- Date inputs go to M4 with `form_fill`, but the T8 harder set names a date picker (BROWSER_AGENT_SPEC.md:272).
- Spec :115/:116 calls the 28 h and 1800 s Claude Code numbers "not reconciled"; clients reconciles them from vendor docs (MCP_TOOL_TIMEOUT against CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT).
- Spec :850 says keep the stand-in key names "so the M2 rerun works"; spec :894 says the stand-in reader does not fit the LBA log.
- Client name: Hermes reports `hermes-agent` (tools/mcp_tool_transport.py:191-195); docs/DEV_SETUP.md sets `--client-name hermes`.

## 2. Open questions for the user (union of all gaps)

Note: the relayed request says "auth given" and "full grid". It does not name the hosted model, the provider, or where the credential is, so those stay open.

Machine and environment
1. Which Mac runs the grid: the remote Mac (repos, Hermes, oMLX, models) or this one (Claude Code and Chrome only, cannot reach oMLX)?
2. Is oMLX up now, and can the other work that shares it be stopped during a grid run?
3. On the remote Mac, are ollama, LM Studio, or litellm installed outside the home folder?
4. Does M3 drive a scratch Chrome (tagged `lba`, `LBA_TEST_ROOT`, per-run audit file) or your real signed-in Chrome (release build, shared audit file sliced by time and client)?
5. May `gaterun seed` (or an equivalent "Always allow") be used on a real profile?
6. Can one scratch Chrome stay up across all tasks of a client run?
7. The client UI in a terminal can take focus from `uidrive`; do the runs go fully headless on an idle computer?

Models and credentials
8. Which Qwen build is the model of record: 4bit (spec, stand-in) or 8bit (current default)?
9. Which hosted model, and is it the same model in the Hermes column and the Claude Code column?
10. Which credential for Hermes hosted (Anthropic key, OpenRouter, Claude Code OAuth token), and for Claude Code (subscription login or `ANTHROPIC_API_KEY`; `--bare` needs a key)?
11. Claude Code x Qwen: is oMLX `/v1/messages` (or `omlx launch claude`) accepted for this cell, given the vendor does not support non-Claude models and no request ever hit that endpoint?
12. For that cell: do MCP tool calls round-trip through the adapter with the qwen3_coder parser, does Claude Code defer tools for a custom model id, how big is its prompt for Qwen, and does the memory guard reject it? Is a spike allowed before the plan fixes the cell?

Hermes
13. How is Hermes rebuilt or run (venv tied to /Users/cleo, `mcp` SDK added by hand last time)? Does a one-shot turn run with only a custom endpoint and no Nous sign-in?
14. Is ae2a81c the Hermes revision of record, given the stand-in ran on an unrecorded older one?
15. May one live call with a token log settle the progress-token question (C2)?
16. Does a fresh HERMES_HOME per run give exactly one `lba mcp` per run, and what happens to the stdio child at run end or gateway idle exit?
17. Is state.db still written per session in gateway mode in a form the old measure.sh can read, or do counts come from stream-json?
18. Do `--oneshot`, the 52 s retry delay, and the `-t` rules still hold on this checkout? What do `timeouts.mcp.tool_call` and the clamps in agent/deadline.py do?
19. Client name of record for Hermes: `hermes-agent` or `--client-name hermes`?

Claude Code
20. Does 2.1.331 accept `--max-turns` (in the docs, not in `--help`)? If not, is the harness time limit the only stop?
21. Does Claude Code send `_meta.progressToken` on MCP calls?
22. What is the right `--allowedTools` pattern for the whole server: `mcp__lba__*` or `mcp__lba`?
23. Is `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0` set for every run, or is the default recorded as a mode?
24. Are eager and deferred both run for each client, or one mode per client with the mode recorded?

Tasks, checks, definitions
25. What exact prompt goes to each client for T01..T05 (only goal lines exist; the T03 values were typed by hand)? May I open the Hermes state.db files to recover the old prompts (SQLite over SMB writes lock files)?
26. What is a "loop", and what is a "fake call"? No written definition exists.
27. Are T01/T02 checks moved from the model's statement to page state (`/204` reports)? Are the stand-in pages copied into test/pages and given report calls?
28. Who writes the harder set (dynamic list, modal, date picker), and does it gate M3 as the stand-in doc says?
29. T23: are files, clipboard, and (per C4) downloads run and recorded as "missing action", or left out until M4? Are pages for hover (mouseenter), file input, and clipboard written now?
30. T23 CAPTCHA and download tasks need a person or an automated answer and the internet (vendor test keys on loopback are untested, D66). Who answers during a run?
31. T9: which malformed shape, per client and mode (C8)? Is "client stopped it" an accepted result? Is a scripted baseline with `test/probe` wanted beside the model runs?
32. Is "what the model does after the fourth call" (UC11) in scope? Identical calls cannot always be proved from the log, because text arguments are masked and the loop key is not logged.
33. Time limit per task (UC5): what value, given 9 to 14 tokens/s on the local model?
34. Is T25 with two real clients part of M3, or only the retry-delay measure (UC16)?

Measurement sources
35. Where do result size (UC17), `page_changed` misses (UC18), and context size (UC20) come from: a capture on the client's MCP stdio, the client's own logs, or new audit keys?
36. UC9: which token method per client (a tokenizer, or bytes/4 as `make toolsize` uses)? Is the client-sent list captured at the model endpoint?
37. May a run id or task id be added to the audit log, or is a distinct `--client-name` per run enough?
38. Is the audit `ts` order strict across two daemons on a shared file?

Harness and process
39. Spec 10.1 says rows are data in one table and "no new script and no verdict file". Is the M3 runner an extension of gaterun (it is its own MCP client; only `cmd` steps run a program; `--step` is g1/g2 and the record is M2.2.md), or a new runner with the reason stated per rule 7?
40. Where does the record live: test/acceptance/M3.md in LBA, or /Volumes/cleo/playwrite/evals/results/<date>-lba.md as EVALS.md section 5 says?
41. Where do per-client configs live: in the LBA repo (generated per run) or in /Volumes/cleo/hermes?
42. Have the M2.2 gates and the seed passed live? No M2.2.md record and no rows beyond runner.json were found. Does M3 planning wait for that?
43. Which deferred-feature list does the epic hold (plan :357 or review F14)? Do P11/P12 epics on GitHub point more items at M3?
44. Is /Volumes/cleo/hermes/REPORT.md the file the spec cites (C6)?
45. Are UC5, UC9, UC11, UC20, UC22 (no spec duty behind them) accepted as M3 scope?
46. What is the real 14-tool `make toolsize` number after #247? May it be run?
47. Not read by any lens: docs/M2.2_PROJECT_PLAN.md beyond lines 137-138, 181, 291-300; the issue drafts; spec 12.5 and 14; act.ts end to end; frame and new-tab code; captcha.ts and handover.ts; E5's definition in playwrite. Should a second pass read them before the plan is written?

## 3. Per repo: added, changed, replaced

These are what the notes imply. Items marked (Q) depend on a question above.

/Volumes/cleo/browser_agent (LBA)
- Added: the five T8 task pages and missing.html under test/pages (none are there on either ref); the harder-set pages; T23 pages for hover, file input, clipboard (Q29); a runner for real clients (Q39); per-run client configs (`--mcp-config` JSON, HERMES_HOME template) (Q41); task data with full prompts and page-state checks; a counter written against the LBA audit format (reuse `internal/audit` as test/investigate/enable.go does); written definitions of loop and fake call; the M3 record form and plan docs.
- Changed: gaterun's fixed names (g1/g2, M2.2.md, m22/ evidence, tag `network` only) if it is reused; spec :313/:314 and docs/DEV_SETUP.md:158 (collision text, after C3 is settled); spec :115/:116 (timeout numbers); spec 17.4:1337 (after C2 is settled); constants after measurement: `ACT_ITEMS` (extension/src/tools/act.ts), `KEEP_MS` (extension/src/grants.ts, branch only), `MOVE_STEPS`/`MOVE_MS`/`PRESS_MS` (extension/src/input.ts:15-17), `QUIET_PERIOD_MS` (extension/src/quiet.ts); T8 and T23 pass bars after the first run; DEV_SETUP client entries (now "unverified on lba"); CLAUDE.md state section and the REPORT.md note; possibly audit keys (Q35, Q37).
- Replaced: the Playwright shim by `lba mcp`; e12_probe.py's log reader by a new one; judging by a person by the runner; text checks of the model's statement by server-log checks. No client-specific code in `lba`.

/Volumes/cleo/hermes (test rig, not a git repo)
- Added: a fresh home per run or per cell with `mcp_servers.lba`; a hosted-provider credential; eager and deferred variants.
- Changed: run_hermes.sh (toolset list without file, terminal, browser, computer_use; `--run-budget`; `--format stream-json`; paths); `prompts`/`resources` moved under `tools:`; model name pinned with quantization.
- Replaced: `mcp_servers.shim` and `shimon` by `lba`.

/Volumes/cleo/hermes/src/hermes-agent (upstream checkout)
- No change. Pin and record HEAD ae2a81c. Rebuild the venv only if the grid runs elsewhere (Q1, Q13).

/Volumes/cleo/playwrite (stand-in)
- Added: nothing, unless the record goes to evals/results (Q40).
- Changed: nothing.
- Replaced as harness of record. Source for copies only: pages, goals, check values, results-table layout, rerun procedure. Do not mine or share proxy/audit.jsonl: it holds 714 calls on real signed-in sites.

/Volumes/cleo/.omlx (remote Mac)
- Added: nothing; no proxy is needed if Q11 is yes.
- Changed: `claude_code` block (mode `cloud`, no tier models) if `omlx launch claude` is used; default model flag per Q8.

Claude Code: config only (per-run `--mcp-config` with `--strict-mcp-config`, `--no-chrome`, `--tools ""`, env variables). Nothing installed or replaced.

## 4. What the M3 plan can fix now, and what waits for the merge

Fix now (same on main and origin/project/12, or outside LBA):
- M3 definition and the T8, T9, T23 rows; T8 pass bars; T23 has none (BROWSER_AGENT_SPEC.md:251, 252, 267, 271-272, 488 on main).
- Spec 10.1 binds M3 harness work (BROWSER_AGENT_SPEC.md:275-292).
- Loop breaker logic: limit 3, any success clears all counts, bad_args and unknown tool count, check precedes arguments (internal/daemon/loop.go:23-24, 181-263; spec :846).
- Argument check order; `additionalProperties: false`; no SDK schema check (internal/daemon/args.go:40-91; tools.go:215).
- Audit base format, path, masking, client tag (internal/audit/audit.go:22-57; internal/paths/paths.go:88 on main; internal/daemon/auditmask.go:98-126; loop.go:92-105).
- Config keys and flags (internal/config/config.go:24-97, 173-199).
- No clipboard and no file-upload path on either ref; both are M4 (internal/daemon/variants.go:219-229; spec :100).
- First values on both refs: `ACT_ITEMS = 20` (spec :1313), D12 timings (spec :1068; extension/src/input.ts:15-17), quiet wait 300 ms (spec :1154).
- `make toolsize` method and the M2.1 record 1,621 / 1,725 (Makefile:112-114; test/investigate/toolsize.go; spec :1246).
- Test bed common to both: test/server base routes and `/204` reports, test/probe, scratch, uidrive, tagged-build rule, m2 pages by category (test/README.md:64-131, 192-262, 310-345; test/gate/README.md:31-123).
- Missing pages on both refs (hover listener, file input, clipboard, dynamic list, modal, date picker).
- Client facts: Hermes headless command, exit codes, gateway lifetime, config keys, timeouts, deferral, validation, guardrail (hermes_cli/_parser.py:149-312; turn_exit.py:16-43; config_defaults.py:521-555, 1936-1971); Claude Code flags, permissions, timeouts, backgrounding, tool search (vendor docs pages headless, cli-reference, env-vars, mcp).
- Model facts: oMLX 0.8.0, models on disk, parser, context and memory guard, speed (/Volumes/cleo/.omlx/settings.json, model_settings.json, logs).
- Stand-in tasks, numbers, and limits (/Volumes/cleo/playwrite/evals/evals.yaml:5-35; proxy/RESULTS.md).
- M2.1 deferrals to M3: D39 evals, D12, D17/F13, F14 features (docs/M2.1_PROJECT_PLAN.md:173, 225, 356, 357).

Wait for the merge of origin/project/12 into main:
- `hand_over`, `tab_add`, `type_secret`, `wait_for` `user_done`: the T23 CAPTCHA task (origin/project/12:internal/daemon/tools.go:184-193; extension/src/captcha.ts, handover.ts).
- Guard removal and site prompts; every T8 and T23 run then needs seeded answers per host and port (origin/project/12:extension/src/checks/site.ts:1-60; test/gate/gaterun/seed.go:21-52).
- Download handling and its result field (origin/project/12:extension/src/downloads.ts; spec 17.4 :1411-1416).
- Audit end keys `rules`, `source`, `answer`, `joined`, `site` (origin/project/12:internal/audit/audit.go:34-65); UC16 counts depend on `joined`.
- Join window and kept answers: `KEEP_MS = 120_000` and the 2026-11-23 mechanism (origin/project/12:extension/src/grants.ts:16; spec :118, :1360-1368); progress every 5 s (origin/project/12:internal/daemon/promptwait.go:431-451); T25 with real clients (origin/project/12 spec:1316; docs/M2.2_PROJECT_PLAN.md:138, 300).
- gaterun, the gate table, `make test-fast`, the M2.2 targets (origin/project/12:Makefile; test/README.md:802-1135; test/gate/gaterun/main.go:93-105).
- Server routes `/download`, `/redirect`, and the `form` log key (origin/project/12:test/server/main.go:65, 114, 169, 235-244).
- m22 pages: download, CAPTCHA, protected actions, login (origin/project/12:test/README.md:325-406).
- Default tool list of 13 (14 with screenshots) and its real size after #247 (origin/project/12 spec:1249, :1317).
- Default-browser preflight check (origin/project/12:test/gate/README.md:143-175).
- All spec line numbers shift (+1 near the top, +3 by section 17) and section 17.4 appears; cite lines only after the merge.
- `make investigate` and `make investigate-m2` stop being runnable (origin/project/12 spec:1313).
- Whether the M2.2 gates passed live: no M2.2.md and only RUNNER-1, RUNNER-2 rows exist today.
```
