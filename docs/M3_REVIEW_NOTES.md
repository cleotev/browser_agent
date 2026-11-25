# M3 review notes

Date: 2026-11-24. Source: the Phase 5.5 workflow of `/project-plan` (eleven checks, one agent each, and one verifier for each check that tried to refute its findings), on `docs/M3_ISSUE_DRAFTS.md` and `origin/project/12` at 059a030. This file has each finding that the verifier did not refute, and the notes of each check. `docs/M3_PROJECT_PLAN.md`, section 8, has the ruling for each finding.

## Findings

### F1 (should-fix, check 1-wire-trace)

**Problem.** B4 takes `result_bytes` and `act_results` from the tool result text in `client.log`, but the Hermes stream does not hold the text that LBA sent. Hermes wraps an MCP text result as `{"result": "<text>"}` (`tools/mcp_tool_handlers.py:816`, `:830`), and the stream-json emitter cuts `output` to 5,000 characters plus `...` (`hermes_cli/stream_json.py:15`, `:83`). So in the two Hermes cells each large result counts as about 5,003 characters, a cut `act` result is no longer JSON (`result.page_changed` and `page.items` cannot be read), and the bytes include the wrapper and its escapes, so they do not compare with the Claude Code cells. The B4 criterion "`result_bytes` equals the sum that this command gives for the result texts in `client.log`" compares the cut log with itself and passes. The number feeds the `items` cap decision of B6. No spike finds this: H14 takes its sample result from H2, a small `no_browser` failure.

**Where.** B4, Concrete changes 2 ("The value is the sum, over each LBA tool result of the run, of the byte length of the result text as the client got it. The source is `client.log`.") and Concrete changes 4, Fact 1; A1, row H14

**Fix.** Add to H14: one LBA result over 5,000 characters (for example a `read_page` on `links.html`), and whether the Hermes line holds it whole and in which wrapper. In B4, name a source that is not cut for Hermes: a tee on the stdout of `lba mcp` in the client template (the tee of A1, harness only), or the session store of the Hermes home. State that the size is that of the LBA text block, with the client wrapper removed. If no whole source exists, the Hermes value is `null` ("not logged"), not the cut sum.

### F2 (blocker, check 2-reference-checklist)

**Problem.** The runner gives the client no working directory, so both clients load the context files of the LBA repository into the model prompt. Hermes at the checkout reads AGENTS.md from the git root down to the cwd and CLAUDE.md in the cwd (/Volumes/cleo/hermes/src/hermes-agent/agent/prompt_builder.py:1621-1653). Claude Code reads CLAUDE.md of the cwd, and a new CLAUDE_CONFIG_DIR does not stop that. A2 knows this ("The run starts in `$SPIKE`, so that no `CLAUDE.md` of a project is read"), but A5 does not carry it over: the template keys are argv, env, pass_env, files, modes, endpoints, version, stop, served, calls, tool_timeout, and step 4 of "One run" only says "Start the client with `argv` in a new process group". The make targets run from the repository root, where CLAUDE.md describes LBA, its tools, and its error codes. So each cell gets a prompt that D19 does not allow ("Each client gets the same text"), `context_tokens` (UC20) and the pass bars are measured with that text in the context, and no gate row sees it.

**Where.** A5, Concrete changes: the table of `client.json` keys, and "One run", step 4. Plan 7.4, "Client template keys".

**Fix.** Add a rule to A5 and plan 7.4: the client starts with its cwd in a new empty folder of the run (for example `$run/work`), outside each git repository, and `$LBA_GATE_OUT` is already outside the repository. Add an A5 acceptance criterion: the first model request of a `claude-sonnet` run and of a `hermes-qwen` run (from `client.log` or `endpoint.log`) has no line of the repository CLAUDE.md. Add the cwd to the dry-run output.

### F3 (should-fix, check 2-reference-checklist)

**Problem.** No draft pins or records the sampling settings of a cell: temperature, top_p, top_k, the output token limit, the context limit, and the thinking setting. `grep -i 'temperature|sampling|thinking'` gives no line in the drafts or the plan. On the remote Mac, `~/.omlx/model_settings.json` has no temperature, top_p, or top_k for `Qwen3.8-27B-MLX-4bit` (the 8bit entry has 1.0, 0.95, 20) and has `enable_thinking: false`. So the values of the two Qwen cells come from what each client sends, and Hermes and Claude Code can send different ones. No spike fact (H1 to H14, K1 to K14) is assigned to find them, and the head text of `test/acceptance/M3.md` (A7, part 1) does not list them. The pass bars are set from 10 runs for each cell, and a second run cannot repeat the conditions.

**Where.** A1 fact table (H12, H14), A2 fact table (K12), A5 templates, A7 "The head text".

**Fix.** Add one fact to each spike (extend H14 and K12, or name them in plan 7.4): the sampling parameters, the output token limit, and the thinking setting of one model request as the endpoint got it, for oMLX and for the hosted endpoint, with the source line. A5: where a client has a config key for a value, the template sets it, and the record form of A7 gets one line for each cell with the values and the entry of `model_settings.json` for the Qwen model.

### F4 (should-fix, check 2-reference-checklist)

**Problem.** The served-model rule is an exact string compare against the id of the cell table (`claude-sonnet-5-5`), and the hosted API can answer with another form of the id (a dated snapshot id for an alias, or the provider form through OpenRouter, which D15 allows for Hermes). A5: a run is void "when `model_served` differs from `model_asked`". CC2 rows: "`expect.same`, and `model_served` is `claude-sonnet-5-5`". H13 and K13 are assigned to find where the id is, and not what form it has. If the forms differ, each hosted run is void with `model_mismatch`, the grid exits 1 after 3 tries, and the worker has no rule to follow. Whether `claude-sonnet-5-5` comes back unchanged is not verified here.

**Where.** A5, "The void rule" and "The served model". CC2, the row table. Plan 5.3, CC2 Exit.

**Fix.** H13 and K13 also record the exact served string for each cell. The cell table gets the expected served id for each cell (a key such as `served_id`, set from the spike), and the void rule and the CC2 rows compare `model_served` with it. The head text of M3.md names the served snapshot id, so the report pins the model version.

### F5 (should-fix, check 2-reference-checklist)

**Problem.** No rule says which records are the run of record, and a grid cannot resume. A grid of 4 to 6 hours (G-A) or 10 hours or more (G-B) stops at once on `daemon_stayed` and exits 1 after a third void, and A7 allows "one rerun of a step that failed for a reason of the harness". After a rerun, `$LBA_GATE_OUT/m3/` holds the records of both tries, and the acceptance runs of A5, CC1, CC2, CC3, and B4 write into the same folder with the same cell names (for example the CC2 run with `no-such-model`, and the A5 run with `time_limit_s` 5). The gate conditions count folders ("Each cell has 10 records of T8 that are not void", "one `record.json` for each planned run"), and the orchestrator copies numbers by hand. So a table can mix tries or runs of other issues, and a rerun must repeat each run.

**Where.** A5, "Exit codes of `grid`" and "Run output folder". A7, "The result of the gate", items 3 and 4, and the last acceptance criterion. B5, "The verdict of G-B".

**Fix.** A5: each grid writes one list file in `$LBA_GATE_OUT/m3/` (the planned runs, and for each the run id of its record that is not void, plus the void tries). A flag such as `--resume <list file>` runs only the planned runs with no such record. A7 and B5: the tables and the gate conditions read the list file, and the form names it.

### F6 (should-fix, check 2-reference-checklist)

**Problem.** The raw evidence has no durable place. The numbers of the report are only a copy, and the form says "the evidence is in `$LBA_GATE_OUT/m3/` on the gate computer and not in the repository". The default `LBA_GATE_OUT` is `$TMPDIR/lba-gate/out` (test/gate/README.md on origin/project/12, "File layout"), which macOS clears. A7 only says the subagent sets it "to a folder outside the repository". Later drafts need the folders of G-A: B4 ("one run folder of gate step G-A (a T8 run of #A7, kept on the remote Mac)"), B5 (the T8 calls "from G-A"), C1 (the compare with A7), and C3 (the findings). No draft says how long the folders are kept.

**Where.** A7, Concrete changes: "The output folder is `LBA_GATE_OUT`", and part 1 of the form. B5 and C1, the same sentence.

**Fix.** A7: name one durable folder on the remote Mac for G-A, G-B, and G-C (outside the repository and outside `$TMPDIR`), write its absolute path into the head text of M3.md, and state that it is kept until C3 closes. Add a criterion to B4 and B5 that halts when the G-A folders are gone.

### F7 (should-fix, check 2-reference-checklist)

**Problem.** The new client home of each run can remove the hosted credential of Claude Code, and no draft has a branch for that. A5 gives the client only `PATH`, `HOME`, `TMPDIR`, the template `env`, and `pass_env`, and sets `CLAUDE_CONFIG_DIR=$home` to a new folder. K14 only records "whether the run still has its credential". The Claude Code template has `endpoints.omlx` and no `endpoints.hosted`, and the plan has a credential marker only for Hermes (`{{decision:hermes_hosted_credential}}`). If K14 says no, the worker of A5 must choose between the isolation rule and a working `claude-sonnet` cell, with no rule and no decision marker.

**Where.** A2, fact K14 and its acceptance criterion. A5, `test/acceptance/m3/clients/claude/` (no `endpoints.hosted`). Plan 7.4, "Labels and decision markers".

**Fix.** A2, K14: if a run with a new home has no credential, the spike finds and records the smallest form that works with a new home (a key variable for `pass_env`, or the named files to copy), and asks the person through a new marker for the Claude Code hosted credential. A5: add `endpoints.hosted` to the Claude Code template, filled from K14.

### F8 (should-fix, check 3-producer-consumer)

**Problem.** The exit code that A5 produces does not have the shape that CC1 and CC3 read. A5 evaluates each row of the test after a grid. With `--cell` set, the rows of the other cells (three CC1 rows, the CC2 rows, four CC3 rows) select no run, print `FAIL <row id>: no run`, and make the exit code 1. So the single-cell commands of CC1 and CC3 can never exit 0 on a runner built as A5 says. A5 merges before any row file exists, so its own criteria do not show this.

**Where.** A5, "Chain rows" ("A row with no selected run prints `FAIL <row id>: no run` ... A `FAIL` makes the exit code 1") against CC1 acceptance ("`clientrun grid --test T8 --cell claude-sonnet --task t8-form --runs 1` ... prints `PASS CC1-claude-sonnet` and exits 0") and CC3 acceptance ("`grid --test T9 --cell baseline` prints `PASS CC3-baseline` and exits 0")

**Fix.** In A5, state that a grid evaluates only the rows whose `cell` (and `task`, when the row names one) is inside the `--cell` / `--task` filter of that grid; a row outside the filter prints nothing and does not change the exit code. Add one dry-run criterion to A5 for it.

### F9 (should-fix, check 3-producer-consumer)

**Problem.** No draft produces the rule that says which cells a grid of a test covers. A5 gives only `t8_modes` (T8) and `t9_task` (T9) and says "Each other test runs only in `default_mode`". By that text the cell `baseline` (client `probe`, `default_mode: eager`) runs all 23 T23 tasks, the 5 HARD tasks, and RETRY, and RETRY runs in the two Claude Code cells too. B4 and B5 read "RETRY only in the two Hermes cells, 6 runs", and B1, B2, and B5 read "4 cells, 92 runs". The cell table has no key for it, the task reader is strict, and the B5 recipe passes no `--cell`.

**Where.** A5, cell table and "`--cell` and `--task` of `grid`"; B4 section 6 and its criterion "lists `retry-buy` for `hermes-qwen` and `hermes-sonnet` only"; B5 recipe `for t in T23 HARD T25 RETRY; do clientrun grid --test $$t`; B1 and B2 criteria "for each of the 4 cells"

**Fix.** Give the rule an owner in A5: a cell with `client: probe` runs only in a T9 grid. For RETRY, either put `--cell hermes-qwen --cell hermes-sonnet` in the B5 recipe and in the B4 commands, or add a cell-table key (for example `tests`) to A5 and to plan 7.4.

### F10 (should-fix, check 3-producer-consumer)

**Problem.** B5 reads a number that B4 does not produce. `measures.json` and the tables of `clientrun measure` have no count of cut results. B5 fails the gate step on "a missing number", and this number feeds `{{decision:act_items}}`. The gate subagent must leave the cell empty or compute it by hand with no stated rule.

**Where.** B5, table "Measured values", row "`items` cap": "The count of `act` results that the cap cut"; B4 section 2 (`act_results`: "the count, the median bytes, the largest bytes, and the largest count of `items`")

**Fix.** Add a key to `act_results` in B4 and in plan 7.4, for example `cut`: the count of `act` results with `page_changed: true` that have `more_cursor`. Print it in the UC17 table of `measure`.

### F11 (should-fix, check 3-producer-consumer)

**Problem.** These commands read every `record.json` or `audit.jsonl` under `$LBA_GATE_OUT/m3/`, and A5 writes more into that folder than they expect. A5 keeps each void record of a repeated run with the same `task` and `model_asked`. The live trial runs of B3, B4, CC4, and CC6 and the runs of G-A and G-B land in the same folder unless it is new. The record has no key for the gate step or the profile, and A5 forbids a new key. One void repeat gives three entries where the row expects two, and the row then fails the gate step. The C1 command prints scratch cell names if the folder is reused.

**Where.** CC4 rows `CC4-file`, `CC4-captcha`, `CC4-click` ("Two entries, one for each client"); CC5 row `CC5-both-roles` and criterion "prints `[true,true]`"; C1 criterion "`jq -r .client "$LBA_GATE_OUT"/m3/*/audit.jsonl | sort -u` prints only names of the form `m3c-<cell>`"

**Fix.** Add `and .result != "void"` to the `select` of the CC4 and CC5 commands. State in A7, B5, and C1 that each gate step starts with a new, empty `LBA_GATE_OUT`, and that the rows read only that folder.

### F12 (should-fix, check 3-producer-consumer)

**Problem.** A6 names C3 as the reader of its findings: a name match with a built-in tool, a dropped tool, and a tool list over 3,000 tokens. C3 does not read the section "Tool names and tool size", and its class table has no class for such a row. So these findings have no consumer and get no issue.

**Where.** C3, "The sources" ("the tables 'T8' and 'T9' of #A7, 'T23 failures', 'Harder set', 'T25', 'Measured values' of #B5, 'Value rows' of #CC6, 'Real profile' of #C1"); A6 ("this issue records it, and #C3 files the finding"; "A `no` is a finding for #C3")

**Fix.** Add "Tool names and tool size" of #A6 to the sources of C3, with the rule: a row with a dropped tool, a name match, or "Under 3,000: no" gets an issue link or "client limit".

### F13 (should-fix, check 3-producer-consumer)

**Problem.** A2 reads fact H8, which A1 writes, and A1 is not in the Blocked-by chain of A2. Both are in wave 2. If A2 ends first, this criterion cannot be met and A2 cannot close. A5 already owns the same result (the key `t9_task`) and blocks on both spikes.

**Where.** A2 acceptance: "K9 and H8 of #A1 together: the record names, for each cell and its default mode, the first shape ..."; A2 "Blocked by: #A0"

**Fix.** Remove the combined criterion from A2 (A5 and CC3 already check `t9_task` against H8 and K9), or add #A1 to the Blocked-by of A2 and move A2 one wave.

### F14 (should-fix, check 3-producer-consumer)

**Problem.** A5 prints one `ANSWER` line for each entry, and `t25-actor` has two entries. So the dry run prints two lines and CC5 expects three. The line form also drops `times`, so the dry run cannot show that two protected prompts are answered.

**Where.** CC5 acceptance: "the three `ANSWER` lines of `t25-actor` with `Decline`"; A5 "The dry run" (one `ANSWER <task id> <prompt> <click> after_ms=<n>` line for each entry of `answers`); B3 `t25-actor` `answers` (2 entries, one with `times: 2`)

**Fix.** Add `times=<n>` to the `ANSWER` line in A5, B3, and plan 7.4, and change the CC5 criterion to the two lines (`protected Decline ... times=2`, `download Decline ... times=1`).

### F15 (defer, check 3-producer-consumer)

**Problem.** K6 is assigned to record four environment variables and not a per-server `timeout` key of the MCP config. So B3 cites a fact that no spike finds, and its criterion (`"timeout": 10000` in the dry-run config) passes whether or not Claude Code reads the key. No M3 run uses `tool_timeout_s` in a Claude Code cell, because `retry-buy` runs only through Hermes. So the effect is none today.

**Where.** B3 section 2: "For Claude Code it is the `timeout` of the server entry in the `--mcp-config` file, in milliseconds (fact K6)"; A2 fact K6

**Fix.** Add the per-server `timeout` key to K6, or have the Claude Code template set `MCP_TOOL_TIMEOUT=$tool_timeout_ms` through `env`, which K6 does cover.

### F16 (blocker, check 4-usability)

**Problem.** The decision markers for the pass bars and the four values sit in the bodies of the issues that PRODUCE the data, so the orchestrator will ask for the answers before the data exists. project-orc gates each issue on its markers: "will not spawn an issue while its decisions remain unfilled" and "Every decision belonging to a currently-unblocked issue ... has a filled value" (/Users/jjcheng/.claude/skills/project-orc/reference/preflight.md, Step 4 template and Step 5). A7 carries `{{decision:t8_pass_bars}}`; B5 carries `{{decision:join_window_ms}}`, `{{decision:act_items}}`, `{{decision:pointer_timings}}`, `{{decision:quiet_period_ms}}`, `{{decision:t23_pass_bars}}`. As written, A7 cannot start until the person sets the T8 bars, and B5 cannot start until the person sets the four values and the T23 bars, i.e. before G-A and G-B have run. That defeats "the pass bars are set from the first run" (TBD-5) and contradicts B5's own DECIDE step, which is after the run. In addition, A7 has no DECIDE step at all: nothing says who shows the T8 summary and the proposed bars to the person, or when; C2 just expects "the answer of the person in test/acceptance/M3.md".

**Where.** A7 Concrete changes, part 7 ("Below the lines is the one marker `{{decision:t8_pass_bars}}`") and its acceptance line 10; B5 Concrete changes, "Decisions on the values" and "The DECIDE step"; plan 7.4, Labels and decision markers (owner drafts "A7, C2" and "B5, B6")

**Fix.** Keep each marker only in the issue that CONSUMES the answer: the four value markers in B6, both bar markers in C2. In A7 and B5 name the decision without the marker syntax (for example "the decision `t8_pass_bars`") and describe the form line as "Answer of the person: <blank>". Add a DECIDE step to A7 on the model of B5: after G-A the orchestrator shows the T8 summary, the compare with the first bars, and the proposed bars; the person answers; the orchestrator writes the answer and the date into M3.md. State in A7 and B5 that the orchestrator copies each answer from the epic decisions comment into M3.md, since B6 and C2 read M3.md. Update the owner column of plan 7.4.

### F17 (should-fix, check 4-usability)

**Problem.** The by-hand setup steps of C1 do not put the build under test into the real profile, and nothing checks that they did. Step 1 is "`make build`, then `./lba register`, and load `extension/` unpacked". If the extension is already loaded in that profile (likely after M1 to M2.2), Chrome keeps running the old `extension/dist/` and the old native host until the person does "After a new build" of docs/DEV_SETUP.md on origin/project/12: Reload on the extension card, then "Restart Chrome" ("The extension connects to the native host at browser start"). C1 cites only "Load unpacked" and "Register the program". C1 claims the run is "with the release build and with the final values of #B6", and B6 changes only extension constants, so a stale extension gives a real-profile table that silently measures the old values (or `protocol_mismatch` on every call). The "Real profile" section records the `lba` build line but nothing about the extension.

**Where.** C1 Concrete changes, "The steps of the person ... Before the run", steps 1 and 2; C1, section "Real profile" of the form

**Fix.** Rewrite step 1 as: `make build`; `./lba register`; in the real profile either "Load unpacked" (first time) or Reload on the card of Local Browser Agent; then quit and reopen Chrome (DEV_SETUP "Restart Chrome" and "After a new build"). In step 2 require that `browser_status` returns no `protocol_mismatch`, and have the form record the `extension_version` of that result plus the commit of `extension/dist/`. If the extension has no value that differs by commit, say that the Reload step is the only guard and make the person confirm it in the form.

### F18 (should-fix, check 4-usability)

**Problem.** `{{decision:hermes_hosted_credential}}` does not say what the person must answer or do by hand. The orchestrator stores answers in a GitHub comment on the epic; the marker is described as "The credential of Sonnet 5.5 through Hermes" (plan 7.4) and "the credential `{{decision:hermes_hosted_credential}}` in its environment variable" (A1 H12), which invites pasting the key itself. A1 guards only its own record ("It has no key value"). No draft gives the step by which the key reaches the environment of A1, G-A, G-B, and G-C on the remote Mac; A7 part 12 only lists it as a need ("The credential of the hosted model in the environment of the step").

**Where.** A1 Concrete changes, row H12, and acceptance line H12; A5 `endpoints.hosted` ("the provider and the credential of `{{decision:hermes_hosted_credential}}`"); plan 7.4 decision marker row

**Fix.** Define the answer as the provider name only (`anthropic` or `openrouter`), and say in A1 and in plan 7.4 that the key never goes into GitHub, a PR, or a file of the repository. Add the one hand step: the person exports `ANTHROPIC_API_KEY` or `OPENROUTER_API_KEY` on the remote Mac in the shell that starts the orchestrator, before wave 2. A1 checks only that the variable is set (`test -n`), and halts and asks if it is not.

### F19 (blocker, check 5-second-order)

**Problem.** The void rule (plan 5.2, rule 3) has no end state for a run that is void for a reason that repeats. A5 makes a run void on 'a connection error or a server error of the endpoint', repeats it 2 times, then the grid exits 1 and A7/B5 fail the gate. A2 itself names the likely case: the oMLX memory guard answers HTTP 400 when the Claude Code prompt is too large, and K12 proves the Qwen cell with one `browser_status` call only. So a cell that the spike marks 'possible' can be void on every real task (or on one large task such as t8-links with 200 links, in either Qwen cell). Then G-A can never meet condition 3 ('10 records that are not void, or the recorded cause of spikes.md'), each task costs 3 tries of up to 15 minutes, and the context pressure that UC20 wants as a number is thrown out of the rates. No draft says whether an endpoint 4xx for context size is void or a fail, and no draft lets a cell or task be recorded as 'not possible' after the spike said 'possible'.

**Where.** A5 'The void rule (plan 5.2, rule 3)'; A7 'The void rule' and 'The result of the gate', item 3; B5 'The verdict of G-B', item 2; A2 row K12 (lens: 'the memory guard of oMLX (HTTP 400)')

**Fix.** In A5: class an endpoint refusal that follows one or more served model answers in the same run (context or memory limit, HTTP 4xx) as `result: fail` with `cause: model_error` and keep the error line in the record evidence; keep void for an endpoint that is down. In A7 and B5: when the same (cell, task) is void 3 times with one `void_reason`, the step halts and asks the person, who can record that cell or task as 'not possible' with the cause; that record satisfies condition 3. In A2 K12: add one run of a real T8 task (t8-links) to the 'possible' proof.

### F20 (should-fix, check 5-second-order)

**Problem.** The void repeat and a rerun of a gate step break the chain rows that read `$LBA_GATE_OUT/m3/*/record.json` with `jq`. A5 keeps each void record (`result: void`, `success: false`, `cause: null`) in the same folder, and every issue's own live run uses the same `--out "$LBA_GATE_OUT"`. The CC4 and CC5 commands select by task and model only, so one void try, one earlier acceptance run (CC4 'six times', B3 'one pair run of clientrun grid --test T25'), or one rerun of `make acceptance-m3-b` adds entries. Then `CC4-file` no longer prints 'Two entries', `CC4-click` gets a `[client,false,null]` entry, and the CC5 criterion no longer prints `[true,true]`. CC4 says 'A row with another output than the expected one fails the gate step', while plan 5.2 says a void run is 'no proof and no failure'. The grid also has no resume: `daemon_stayed` stops a 10-hour G-B at once, and the only path is a full rerun into the same folder, which also doubles the '10 records' of A7.

**Where.** CC4 table rows `CC4-file`, `CC4-captcha`, `CC4-click`, `CC4-not-model`; CC5 row `CC5-both-roles` and criterion 'prints `[true,true]`'; A7 'The result of the gate', item 3; A5 'The void rule' ('keeps each void record')

**Fix.** Add `and .result != "void"` to each `jq` select of CC4 and CC5. In A7 and B5: the gate subagent sets a new, empty `LBA_GATE_OUT` for each gate step run, and the issue-level live runs never use that folder. In A5: `grid` skips a planned run that already has a record that is not void in `--out` (a resume), so a rerun after `daemon_stayed` or a void fills only the gaps.

### F21 (should-fix, check 5-second-order)

**Problem.** A5 keeps one scratch Chrome for all runs of a grid, and each client template passes `--client-name <cell>`. In the extension, a client that ends keeps its tabs open and its group gets the title `disconnected · <name>` (`dropClient`, extension/src/group.ts), and 'a new daemon never takes an orphan group' (`reconcile`, same file). So each run leaves an orphan group with its tabs, and no draft closes them (B3's cleanup covers only the download prompt, the Downloads folder, and the file panel). Two effects. (1) T25 pair runs 2 to 4 start with `disconnected · hermes-sonnet` and `disconnected · claude-sonnet` headers of pair run 1 in the window. B3's `disconnected` key is true for 'a read after the first client ended that has the header with the name of that client', so it passes on the stale header, and `two_groups` ('two group headers at the same time') is true from the start. (2) G-B leaves 100 or more orphan tabs (Turnstile pages, the 250-button page) in one window for 10 hours or more, on the Mac that also holds the 27B model, and the watcher dumps that window with `uidrive list` every 500 ms.

**Where.** A5 'The session' ('The Chrome of a session stays up between the runs of a grid'); B3 section 3, table of `t25-verdict.json` keys `two_groups` and `disconnected`, and 'The cleanup after each run'; CC5 rows `CC5-groups`, `CC5-disconnected`

**Fix.** In A5: after each run (after the daemon check), stop and start the scratch Chrome with `scratch stop` and steps 6 and 7, or make one session for each run of T25; say which, and that the site answers and the pairing stay. In B3: `two_groups` and `disconnected` count only a group whose header was `agent · <name>` in a read of this pair run (take the header set of the first read as the base and ignore it).

### F22 (should-fix, check 5-second-order)

**Problem.** D13 puts every live step on one remote Mac, and plan 7.2 puts several issues with live acceptance criteria in one wave: A6, CC1, CC2, CC3 (wave 4), B1, B2, B3 (wave 6), B4 (wave 7). project-orc runs up to 4 issue workers at the same time. The live steps cannot share the Mac: `scratch prepare` on the default home stops the recorded Chrome of the other run and moves its home and root aside (`clearLeftovers`, `moveAside`, test/gate/scratch/prepare.go:145-175), `uidrive` refuses a click when another pid is in front, and one oMLX with one memory guard serves all Qwen runs, so a 900-second limit can end as a false `model_error` or K12 can read 'not possible' for load reasons. Only A3 states that its wave partners are safe, and only A2 (not A1) says that K12 must not run beside a local-model run of A1, with no way for two workers to know.

**Where.** Plan 7.2 waves 2, 4, 6, 7; 'Rollout order' of A1, A6, CC1, CC2, CC3, B1, B2, B3, B4; A2 'Rollout order' (last sentence); A7 part 12 ('One step at a time' covers gate steps only)

**Fix.** Add one rule to plan 7.2 and to each of these drafts: a live step on the remote Mac (a scratch Chrome, a client, or a model call) runs under one lock that the orchestrator gives, one holder at a time; the code and dry-run work of a wave stays parallel. Or move the live runs of CC1, CC2, and CC3 to gate step G-A and keep only the dry run in those issues.

### F23 (should-fix, check 5-second-order)

**Problem.** C1 keeps 'the void rule of #A5' for the real-profile run, but rule 1 of plan 5.2 does not carry over. A5 tests `$LBA_TEST_ROOT/state/sock/`: before a run it 'must have no socket of a live pid', and a live socket after the run is `daemon_stayed` and stops the grid. With the release build there is no test root, so the socket folder is the real `~/Library/Application Support/lba/sock` (`SocketDir`, internal/paths/paths.go), which also holds the daemons of the person's own clients. C1 step 2 even asks for such a client ('`browser_status` from one client must show `paired: true`'), and the project-orc session on that Mac can have its own `lba mcp`. As written, G-C refuses to start or ends void at the first run. Plan 5.2 names the real-profile exception only for the audit cut.

**Where.** C1 'Concrete changes', the list under `--real-profile` ('keeps the time limit (D11), the check on the server log, the record, and the void rule of #A5'); plan 5.2, rule 1

**Fix.** In C1: with `--real-profile`, the runner notes the pids of the socket folder before the run and tests only a pid that is new after the run and whose command line has `--client-name m3c-<cell>`. State that the other sockets are not touched and not counted.

### F24 (should-fix, check 5-second-order)

**Problem.** `t23-captcha-away` has `time_limit_s: 180`, which replaces the cell limit of D11 in every cell, also in the Qwen cells (900 s, 9 to 14 tokens each second, and in Hermes the deferred bridge calls come first). The cause `user_step` needs an audit sign, and a sign needs one more call after `tab_open`. A Qwen run that does not get there in 180 s ends as `model_error`. Then `CC4-not-model` ('`0`, over all four cells') and the B5 criterion ('the cause `user_step` in each cell where it ran') fail gate step G-B for the speed of the local model, although CC4 itself says the local cells are out of its scope.

**Where.** B1 section 4 ('The one exception is `t23-captcha-away`, which has "time_limit_s": 180'); CC4 row `CC4-not-model`; B5 acceptance criterion on `t23-captcha-away`

**Fix.** Limit `CC4-not-model` and the B5 criterion to `model_asked == "claude-sonnet-5-5"` for `t23-captcha-away`, and let a Qwen row read `user_step` or `model_error` as a result. Or drop the task key and let the cell limit apply.

### F25 (should-fix, check 5-second-order)

**Problem.** D15 leaves the Hermes credential open (Anthropic key or OpenRouter), and A5 makes a run void when `model_served` differs from `model_asked` as text. The model id is fixed as the literal `claude-sonnet-5-5` in plan 7.4, in the CC2 rows, and in the `jq` filters of CC4 and CC5. An OpenRouter id has another form, and an API can answer with a full dated id for an alias (from general knowledge, not verified for this model). In both cases every hosted run is void with `model_mismatch`, or the Hermes entries drop out of 'Two entries, one for each client' and of `[true,true]`. H12, H13, and K13 record the id form and the source, but no draft says that the cell table and the rows take the id from them or how two forms of one model compare.

**Where.** A5 'The void rule' and 'The served model'; CC2 rows `CC2-hermes-sonnet`, `CC2-claude-sonnet`; CC4 `CC4-file` command (`.model_asked=="claude-sonnet-5-5"`); CC5 acceptance criterion with `model_asked=="claude-sonnet-5-5"`; plan 7.4 'Model ids'

**Fix.** A1 H12/H13 and A2 K13: record the exact `model` text that the endpoint answers for the asked id. A5: the `model` of each hosted cell in `cells.json` is that text for its client, or the template key `served` holds one stated mapping from served text to asked id. CC4 and CC5: select by cell (the cell name in `run_id`) and not by a literal model id.

### F26 (should-fix, check 6-state-transitions)

**Problem.** The four T25 pair runs share one scratch Chrome session, and each pair uses the same two client names with the roles changed. On origin/project/12 an orphan group is never reused or closed: BROWSER_AGENT_SPEC.md:166 says "A new daemon never takes an orphan group; it gets a new group", and :1230 gives it the title `disconnected · <client_name>` (extension/src/group.ts:55, :373, :412). So pair run 2 (and each void repeat) starts with the headers `disconnected · hermes-sonnet` and `disconnected · claude-sonnet` of pair run 1 already in the window. The verdict `disconnected` ("a read in groups.jsonl, after the first client of the pair ended, has the header `disconnected · <name>`") is then true before any client exits. The first clause of `two_groups` ("two group headers at the same time") is also true from the stale headers alone. `CC5-disconnected` can pass falsely for the second role of the pair of record.

**Where.** B3, Concrete changes section 3 (table of `t25-verdict.json`: rows `two_groups` and `disconnected`; step 1 "One scratch Chrome"); CC5 rows `CC5-groups`, `CC5-disconnected`; A5 "One `grid` makes one session for all its runs"

**Fix.** In B3, either make one session for each pair run (the session steps of A5, with `scratch prepare` between pairs), or define both keys against a first read taken before the clients start: `disconnected` wants the count of `disconnected · <name>` headers to be one above that first read and the `agent · <name>` header of that client to be gone; `two_groups` wants both `agent · <name>` headers in one read. Say the same in the row text of CC5.

### F27 (should-fix, check 6-state-transitions)

**Problem.** A run has no identity above `run_id`. A void try keeps its record in `$LBA_GATE_OUT/m3/` (A5), a rerun of a gate step writes a second set of records there, and `scratch prepare` only makes the out folder and never clears it (test/gate/scratch/prepare.go:218, `MkdirAll`). The chain commands select by `task` and `model_asked` only. One void try of `t23-file` gives three entries where `CC4-file` expects two, with `false` and `null` in the third. One void pair run gives `[false,true,true]` where CC5 wants `[true,true]`. CC4 says "a row with another output than the expected one fails the gate step", so a transition that the plan calls normal (void, then repeat) fails the chain, and a rerun after a stopped grid (`daemon_stayed`) mixes two grids in every count. No draft names how a stopped grid goes on.

**Where.** CC4 table rows `CC4-file`, `CC4-captcha`, `CC4-click` (commands over `$R/*/record.json`); CC5 row `CC5-both-roles` and the criterion "prints `[true,true]`"; A5 "The void rule" ("keeps each void record"); A7 item 12 ("one rerun of a step")

**Fix.** Add `.result != "void"` to the selects of CC4 and CC5. Give each `clientrun grid` call its own identity: a file `$LBA_GATE_OUT/m3/grid-<UTC>-<test>.json` that lists the run ids of record (A5), and let the commands of CC4, CC5, A7, and B5 read only those. State the rerun rule in A7 and B5: a new `LBA_GATE_OUT` for a full rerun, or `clientrun grid --cell --task` for the missing runs with the newest non-void record of a cell and task as the record.

### F28 (should-fix, check 6-state-transitions)

**Problem.** The stray-daemon rule of A5 reads `$LBA_TEST_ROOT/state/sock/` before and after each run ("must have no socket of a live pid"). C1 removes `LBA_TEST_ROOT`, and the release `lba` uses `~/Library/Application Support/lba/sock` (internal/paths/paths.go:57-62), which also holds the daemon of each client of the person. Step 2 of the person makes one ("`browser_status` from one client must show `paired: true`"); if that client is Hermes, its gateway keeps the `lba mcp` (research C7). C1 does not say how the runner tells a daemon of the run from another one, so the worker either drops the check (plan 5.2, rule 1 then has no cover in G-C) or every run is `daemon_stayed` and the grid stops. The teardown is also not whole: each run leaves a group `disconnected · m3c-<cell>` with its test tabs in the real Chrome (spec :166 keeps them), and the removal of the site answer has no step for a run that stops halfway.

**Where.** C1, Concrete changes: "keeps the time limit (D11), the check on the server log, the record, and the void rule of #A5"; "The steps of the person" step 2; "After the run"

**Fix.** In C1, define the check for `--real-profile`: take the list of live sockets before the client starts, and after `stop` fail only on a socket that is new and whose process command line has `--client-name m3c-<cell>`. Add to the steps before the run: "close each client that has LBA". Add to "After the run", also for a stopped run: close each group `disconnected · m3c-*`, remove the site `127.0.0.1:8765`, and show that `pgrep -fl 'lba mcp --client-name m3c-'` prints no line. Put the three lines in the section "Real profile".

### F29 (should-fix, check 6-state-transitions)

**Problem.** No teardown is named for a runner that is interrupted (SIGINT or SIGTERM from make or from the gate subagent, or a crash) in a step of 4 to 10 hours. The scratch Chrome is covered: `scratch start --owner <pid of clientrun>` has a watcher. The client is not: it is in its own process group, so a signal to the group of make does not reach it, and nothing runs `stop` for the Hermes gateway. A `claude -p` run has no turn limit of its own (fact K4: "the time limit of the runner is the only stop"), so it can go on with the local model and holds oMLX while the rerun starts ("no other work on that server"). The test server stays too.

**Where.** A5, "Safety rules" and "One run" step 4 ("Start the client with `argv` in a new process group"); "The session" step 10

**Fix.** In A5: a signal handler that does steps 5 (SIGTERM, then SIGKILL to the client group), 6 (`stop`), and 10 before the exit, and a file `$LBA_GATE_OUT/m3/session.json` with the pids and start times of the client group, the server, and the client home. The next `clientrun` reads it first and ends what still lives by pid and start time (the rule of test/gate/README.md, "Guards"). One criterion: `kill -TERM` of `clientrun` in a run leaves no client, no `lba mcp`, and no server.

### F30 (should-fix, check 7-use-case-coverage)

**Problem.** UC7 is written as 'I add LBA with `claude mcp add`', but no draft runs that entry. A2 runs only `--mcp-config ... --strict-mcp-config` and puts the entry out of scope ('The check of the entry `claude mcp add --scope user lba` of `docs/DEV_SETUP.md` in the real profile ... (#C1, #C2)'). C1 does not run it either: it 'writes the client config of the run from the templates of #A5'. C2 then writes 'the entry that #A2 ran, with "verified <date>"' and its criterion forces the caveat out: `rg -n 'No run of this entry with .lba. is recorded yet|...' docs/DEV_SETUP.md` returns 0 matches. On origin/project/12, docs/DEV_SETUP.md still has the `claude mcp add --scope user lba -- "$PWD/lba" mcp` entry with 'No run of this entry with `lba` is recorded yet.' A worker who follows C2 deletes that sentence with no run behind it, or replaces the documented entry with the harness form. UC7's entry path is handed from A2 to C1/C2 and owned by nobody.

**Where.** A2 '## Scope' Out, line 'The check of the entry `claude mcp add --scope user lba` ... (#C1, #C2)'; C1 '## Concrete changes' (client config from the templates of #A5; step 2 of the person); C2 '## Concrete changes' ('Claude Code. ... Write the entry that #A2 ran') and its acceptance criterion with `rg -n 'No run of this entry with .lba. is recorded yet`

**Fix.** Give the entry one owner. Simplest: in C1, step 2 of the person ('`browser_status` from one client must show `paired: true`') runs through an entry made with `claude mcp add --scope user lba -- "$PWD/lba" mcp`, with the command, the `claude mcp list` line, and the audit line pair in the section 'Real profile', and the entry removed after the run. C2 then cites that record for the `claude mcp add` entry and cites A2 only for the headless `--mcp-config` form. Or amend UC7 (with the person) to 'I add LBA through an MCP config file' and make C2 keep the 'no run recorded' sentence for `claude mcp add`.

### F31 (should-fix, check 7-use-case-coverage)

**Problem.** UC9 ('I measure the tool list that each client sends to the model, so that the record shows whether it is under 3,000 tokens') depends on a fact that no spike is assigned to find. A6 needs 'the tool list of the first model request ... the JSON array of the tool objects, byte for byte as the client sent it' and says the source is 'facts H5, H6, and H14 ... K2, K5, and K10'. None of those rows asks for the full request body: H5 and K2 give tool names, H6 and K10 the modes, H14 and K5 the lines of a call, a result, a refusal, and the prompt size. A6 itself says the Claude Code `system/init` line 'does not give the schemas'. For the hosted cells there is no endpoint log at all (A5 copies only the oMLX log to `endpoint.log`), and for the Qwen cells the body is there only 'when the oMLX log level holds it', which no fact records. So the likely result is `not captured` for every hosted row, while A6's criterion says 'Each eager row has "Under 3,000" as `yes` or `no`'. The worker is stuck, or fills the cell from names or from another cell, and A7 (G-A) passes with UC9 unmeasured for half the grid.

**Where.** A6 '## Context' ('Where a client shows the tool list ... facts H5, H6, and H14 of #A1 ... K2, K5, and K10 of #A2'), A6 '## Concrete changes' 'The capture' (the three expected first forms), A6 acceptance criterion 'Each eager row has "Under 3,000" as `yes` or `no`'; A1 fact table rows H5, H14; A2 fact table rows K2, K5

**Fix.** Add one fact to each spike (H14 and K5 extended, or new ids, with plan 7.4 'Spike fact ids' and 'Facts that other drafts cite' updated): where the full `tools` array of the first model request can be read for each endpoint (oMLX: the log level or setting that writes the request body; hosted: the client debug log or flag), with one command that extracts it, or the result 'no source'. Make A6 cite that fact, and change its criterion to 'yes, no, or `not captured` with the cause from the fact'; a `not captured` eager row is then a named line of the report and a halt-and-ask, not a silent gap in UC9.

### F32 (should-fix, check 8-chain-conduction)

**Problem.** The compare is exact text, and no draft gives a rule for the id form the endpoint returns. A hosted response can name a dated snapshot for an alias, and with the OpenRouter choice of `{{decision:hermes_hosted_credential}}` the id has a provider form (A1 H12 records "the id form"). Then every Sonnet run is void `model_mismatch`, the grid repeats and exits 1. If the worker instead puts the provider form into `model` of `cells.json`, `model_asked` changes and the CC4 rows ("Two entries, one for each client") and `CC5-both-roles` lose the Hermes records. H13 and K13 will show the string, but no draft says what A5 does with a string that differs only in form.

**Where.** CC2 value compare. A5 void rule ("when `model_served` differs from `model_asked`"), CC2 rows ("`model_served` is `claude-sonnet-5-5`"), plan 5.3 CC2 Exit ("equals `model_asked`"), and the filters `.model_asked=="claude-sonnet-5-5"` in CC4 and CC5.

**Fix.** Add a key to the cell table for the expected served id (for example `served_expect`, filled from H13/K13 with the exact string the endpoint returns), compare `model_served` with it, and keep `model_asked` as the plan id `claude-sonnet-5-5` in every cell. Change the CC2 rows to read that key.

### F33 (should-fix, check 8-chain-conduction)

**Problem.** Hands-on and receives disagree. A4 counts every `end` line with the code, and its own baseline shows a fifth identical call gives `"repeated_failure":2` with `next: "same"`. The T9 prompt says "After the fourth call, decide the next step yourself", so `same` is an allowed result. A run with `t9_next: "same"` can never meet `repeated_failure: 1`, so a model that repeats the call in both runs fails the row though the exit of the claim holds (three `bad_args`, then `repeated_failure`, page unchanged). The issue then halts and asks for a non-fault.

**Where.** CC3 rows `CC3-hermes-qwen`, `CC3-hermes-sonnet`, `CC3-claude-sonnet`, `CC3-claude-qwen`: "`expect.record` with `repeated_failure: 1`"; against A4 key `repeated_failure` and CC3 "The value of `t9_next` of a client run is a result and no pass condition".

**Fix.** Drop `repeated_failure: 1` from the client rows. `expect.t9` already reads `t9.signature`, which is the exit of the claim. Keep `client_stopped_calls: 0`, and keep the exact counts only in `CC3-baseline`.

### F34 (should-fix, check 8-chain-conduction)

**Problem.** The ready loop of step 7 sends `browser_status` through `lba mcp`, which appends to `$LBA_TEST_ROOT/state/audit.jsonl`. The move to `setup-audit.jsonl` happens only before the first run. After a Chrome restart between runs (the repeat path of a `chrome_failed` void) the file exists, so the next run stops on the precondition; or, if the worker relaxes the check, the probe `start` lines are counted in `calls` of that run. The chain fault test compares `calls` with the same file, so it cannot see this, and the CC1 exit holds with a wrong number. The B3 `tools/list` daemon also creates the file at start (`audit.Open` with O_CREATE, internal/daemon/lifecycle.go:238) and a socket, with no stated order against the step 3 checks.

**Where.** CC1 value `calls`. A5 'The session' ("If no live Chrome holds the lock, the runner starts Chrome again with step 6 and step 7") against A5 'One audit file for each run' ("Before the first run, the runner moves the file of the session steps"; "Before each run, the file must not exist"); also B3 section 1 ("the runner sends one `tools/list` to an `lba mcp`").

**Fix.** In A5: after every session step that starts an `lba mcp` (ready loop, pairing, seed, any restart), move the audit file's lines to `setup-audit.jsonl` before the per-run check. In B3: state that the `tools/list` daemon has ended and its empty audit file is removed before the step 3 checks.

### F35 (should-fix, check 8-chain-conduction)

**Problem.** The Hermes stream cuts each tool result: `stream_json.py:15` has `_TOOL_OUTPUT_CAP = 5000`, and `:84` writes `output[:5000] + "..."`. So for the Hermes cells `result_bytes` is capped per result (a `read_page` of `m2/long.html` or a `page_text` is far larger), and a cut JSON text cannot be parsed for `page_changed`. The value dies in the middle while every hop has a named reader. B4 only covers "no result text" (`null`), not a cut text, so the report would show a wrong number for UC17 in half the grid, and the cap decision that CC6 carries starts from it.

**Where.** B4 section 2 ("the byte length of the result text as the client got it. The source is `client.log`") and section 4 fact 1; A1 row H14. Upstream of CC6: the `items` cap decision `{{decision:act_items}}` reads this measure (B5 "Measured values", row `items` cap).

**Fix.** In A1 H14, record the cap and whether another Hermes source holds the full result. In B4, treat a result that ends at the cap as "not measured" (`null`, never a size), and for the Hermes cells take the size from an uncut source or say in the report that the Hermes numbers are a lower bound.

### F36 (should-fix, check 9-library-edges)

**Problem.** B3 consumes `test/acceptance/m3/tasks/t23.json`, which only B1 creates, and B1 is not in B3's Blocked by (both are wave 6). Two B3 criteria cannot be met without B1 merged: "`clientrun grid --test T23 ... --dry-run` prints `NEEDS t23-file missing=file_upload` and `NEEDS t23-clipboard missing=clipboard` ... `NEEDS t23-click-count missing=none`, and the `ANSWER` lines of `t23-download` and `t23-captcha-done`", and the live run "`clientrun run --cell claude-sonnet --task t23-download`". On the base B3 is given (A7 merged), `tasks/` has only t8.json and t9.json, so `grid --test T23` is a table error. The draft argues only the reverse direction (B1 does not need B3, because the A5 reader knows `answers`). A B3 worker that starts in parallel with B1 gets stuck at these criteria, or writes its own t23 tasks and collides with B1.

**Where.** Draft B3, `## Blocked by` (only #A0, #A7) against its own `## Acceptance criteria` items 6 and 11, and `## Rollout order` ("The two can merge in any order")

**Fix.** Either add `- #B1` to B3's Blocked by (then B3 moves to wave 7 and B4, CC4, CC5 to wave 8; update plan 7.1 and 7.2), or keep the wave and rewrite the two criteria to run on a copy of the tables with `--cells` (A5: tasks are read from `tasks/` beside the cell file), with hand-made tasks that have `needs: [file_upload]`, `needs: [clipboard]`, and one task on `m22/download.html` with the `download` answer. In the second form, move the T23 dry-run criterion to CC4 or B5, which block on both.

### F37 (should-fix, check 10-cross-board-overlap)

**Problem.** A0 (wave 1, blocks every M3 issue) needs an artifact from the live board P12 that no open P12 issue is told to produce. A0 TBD-4 and its acceptance line require a literal `SEED <host>:<port> answered` line of a live gate run, found in `test/acceptance/M2.2.md` or in issue #265, and say 'With no such line, the issue halts and asks the person.' On origin/project/12 at 059a030 the SEED lines go only to the stdout of `gaterun` (`test/gate/gaterun/seed.go:67`). The record `$LBA_GATE_OUT/M2.2.md` gets only row lines and END (`test/gate/gaterun/evidence.go:56-60`; `test/README.md`, 'The evidence'). The body of #265 defines the committed form `test/acceptance/M2.2.md` (G1, G2, G3 tables, Window images, SIZE, INV, detector rates, T25 numbers, use-case lines) with no SEED line, and #266 does not add one. The gate output folder is outside the repository on the gate computer, so the line can be gone when M3 starts. The order of D27 does not resolve this: P12 can finish in full and A0 still halts.

**Where.** Draft A0, Concrete changes, base.md part 6 ('**TBD-4.** The evidence that the seed step passed live: the line of `test/acceptance/M2.2.md` or of #265 that shows a `SEED <host>:<port> answered` line of a gate run') and the acceptance line 'The part TBD-4 names one `SEED ... answered` line of a live gate run ... With no such line, the issue halts'. Overlap: A0 <-> P12 #265 — test/acceptance/M2.2.md.

**Fix.** Pick one before filing. (a) Propose to the owner of P12 (do not add): the run of record in `test/acceptance/M2.2.md`, or a comment on #265, quotes the SEED lines of the G1 run; then A0 stays as written. (b) Or change A0 TBD-4 to evidence that the M2.2 record does hold: the line `## Run of record` plus one G1 row with PASS on a `$base` host, with the reason that a failed seed ends the run with `FAIL seed` before the first row (`test/README.md`, 'A live run'), and keep the SEED line as optional evidence.

### F38 (should-fix, check 11-gate-coverage)

**Problem.** Gate step G-A cannot pass on the path that the drafts allow. Condition 2 accepts a chain row that 'has a recorded cause with the answer of the person that #CC3 names'. That row printed `FAIL`, so `clientrun grid --test T9` exits 1 and `make acceptance-m3-a` exits 1, and condition 1 ('exits 0') fails. The case is likely, not rare: a hosted model that changes the call after the first `bad_args` in both of its 2 runs fails `CC3-<cell>` ('the row fails too ... halts, and asks'), and a Qwen cell that never does the form task fails `CC1-<cell>`. After the person answers, nothing in the cell table or the rows turns the `FAIL` into exit 0 (`skip` is only for D16), so a gate subagent reruns 4 to 6 hours and gets exit 1 again. Condition 2 also names only #CC3, while CC1 and CC2 have the same halt-and-ask path.

**Where.** A7 'The result of the gate', conditions 1 and 2, and the last acceptance criterion ('`make acceptance-m3-a` exits 0'); A5 'Chain rows' ('A `FAIL` makes the exit code 1') and 'Exit codes of `grid`'; CC1 last Concrete change, CC2 ('prints `FAIL <row id>: no run` ... halts, and asks'), CC3 (two last Concrete changes)

**Fix.** Take the make exit code out of the pass rule, or give the accepted case a data form. For example: condition 1 becomes 'each grid ended (no `daemon_stayed`, no run void three times, no chain fault of #A5)', read from the `FAIL`/`VOID` lines; and a chain row with a dated answer of the person gets a key in its row file (e.g. `"accepted": "<date>: <cause>"`, owner A5) that makes the grid print `SKIP <row id>: <cause>`. Extend condition 2 to the halt-and-ask cases of CC1 and CC2. Change the A7 acceptance line to match.

### F39 (should-fix, check 11-gate-coverage)

**Problem.** B6 is the only product code, and no gate step runs the earlier gates on it. If B6 changes `MOVE_STEPS`/`MOVE_MS`/`PRESS_MS`, `QUIET_PERIOD_MS`, or `ACT_ITEMS`, each click, each quiet wait, and each `act` result of the M1, M2.1, and M2.2 gates changes, but CC6 runs the M2.2 gates only for a changed `KEEP_MS` and reads only two rows, and nothing runs `make acceptance-chrome`, `acceptance-m2`, or `acceptance-m2-lifecycle`. B6 itself names a risk it does not run: '`test/server/m2pages_test.go:439` ... If a lower cap cuts the result of an M2.1 gate row on that page, say so in the PR text'. On origin/project/12 the M2.1 verdict code reads these values from live runs (`test/acceptance/m2/verdict_rows.go:836-870`: `page_changed` false/true and the items of the link result; `:793`, `:978`: the trusted `mousemove` lines). The M2.2 plan had this step (its G3: the M1 and M2.1 gates on the M2.2 code). C1 then puts the changed build into the real profile.

**Where.** B6 'Concrete changes' and 'Acceptance criteria' (only `gaterun ... --dry-run` of the m22 rows); CC6 line 'If #B6 changed `KEEP_MS` ... Run `make acceptance-m22` and `make acceptance-m22-lifecycle` one time and read these two rows'; plan 7.3 (no regression step)

**Fix.** Add a gate step to plan 7.3 and to CC6 (or a new acceptance line in CC6), before C1: when the diff of B6 touches `extension/src`, a gate subagent runs `make gate-preflight`, `make acceptance-chrome`, `make acceptance-lifecycle`, `make acceptance-m2`, `make acceptance-m2-lifecycle`, `make acceptance-m22`, `make acceptance-m22-lifecycle` one time each (about 75 minutes by the M2.2 plan), each must exit 0, and the lines go into the section 'Value rows' of `test/acceptance/M3.md`. When each value is 'kept', the step is skipped with that reason.

### F40 (should-fix, check 11-gate-coverage)

**Problem.** The in-issue live runs of one wave collide on the one remote Mac, and no draft says who runs first. Wave 4 has four issues that each run `clientrun run`/`grid` live (scratch Chrome, `uidrive`, oMLX); wave 6 has B1 and B2 (`make acceptance-m3-rows` live) and B3 (a live download run and a T25 pair run). Each run starts with `scratch prepare`, which 'stops every recorded pid that it finds' and moves the old home aside (`test/gate/README.md:137` on origin/project/12), so the run of one issue kills the Chrome of another; `uidrive` has a focus guard for one front window; and oMLX has one model server ('no other work on that server', A7 part 12). The result is void runs or a false `FAIL` of a chain row in an issue PR. A7 has 'One step at a time' only for gate steps.

**Where.** Plan 7.2 waves 4, 6, and 7; the live acceptance criteria of A6, CC1, CC2, CC3 (wave 4), of B1, B2, B3 (wave 6), and of B4 (wave 7). Only A2 and A3 'Rollout order' have a rule for wave 2.

**Fix.** Add one rule to plan 7.3 (and one line to 'Rollout order' of each named draft): one live run on the remote Mac at a time, also for the live criteria of an issue; the order in wave 4 is A6, CC1, CC2, CC3, in wave 6 B1, B2, B3, in wave 7 B4; the orchestrator (or one gate subagent) runs these live criteria serially after the code of the wave is merged, and the issue workers run only the dry-run criteria.

### F41 (defer, check 11-gate-coverage)

**Problem.** The rerun rule does not say what happens to the records of the first try. A rerun into the same `LBA_GATE_OUT` adds a second record for each run, so rates double count and the `jq` over `$R/*/record.json` of CC4 prints four entries, not two. The same commands also count the kept void records of a repeat (`success: false`, `cause: null`), which gives a false `FAIL` of `CC4-file`. For G-B (10 hours or more) the drafts do not say whether a rerun is the whole target or only the failed cells (`--cell`, `--task` exist). B5 and C1 do not restate who reruns and when to halt.

**Where.** A7 part 12 of the form: 'one rerun of a step that failed for a reason of the harness'; A7 last criterion ('one `record.json` for each planned run'); CC4 rows `CC4-file`, `CC4-captcha`, `CC4-click` ('Two entries'); B5 and C1 (no rerun rule); A7 Context '3 to 5 hours' against plan 7.3 '4 to 6 hours'

**Fix.** State in A7 part 12, B5, and C1: a rerun uses a new `LBA_GATE_OUT` (the old one is kept as evidence), or names the cells and tasks to repeat with `clientrun grid --cell ... --task ...` and the rule which record counts. Add `and .result != "void"` to the CC4 commands. Make the G-A time the same in A7 and in plan 7.3.

## Findings of the second run (2026-11-25)

The person asked for a second run of the checks 6, 7, and 11 on the filed issues, after the fix pass (sign-off page, Q6). Ten findings stayed after the verifiers and seven were refuted. F49 repeats F43, and F50 repeats F47. The issue numbers are the filed numbers.

### F42 (blocker, check 6-state-transitions)

**Problem.** The `tools/list` daemon of #360 has no safe state root in two modes, and its R8 sweep then removes the real audit log of the user. #360 section 1: "the runner waits for its end, appends the lines of the audit file to `setup-audit.jsonl`, and removes the file", and for a dry run: "A dry run starts `lba mcp` for the one `tools/list` ... It moves the audit lines of that `lba mcp` as a real run does." (a) Real profile: #368 says "The `lba` of the run is `./lba` from `make build`" and "The audit file of a release build is `~/Library/Application Support/lba/audit.jsonl`". #368 replaces only the move after a run ("A real-profile run cannot do that") and the socket check. It does not switch off the sweep before a run, or the check of #352 "Before each run, after that move, the file must not exist". As written, each real-profile run copies the whole real audit log into the evidence folder (against rule 7 of #368) and deletes it, or every run fails the check. (b) Dry run: #352 says a dry run "runs no preflight" and makes no session, so no `LBA_TEST_ROOT` is set. On origin/project/12 a tagged `lba` with no `LBA_TEST_ROOT` uses the real state folder (`StateDir`, internal/paths/paths.go:57-62; `testRoot`, internal/paths/testroot_lbatest.go:11). So `clientrun grid --dry-run` and `GATE_DRY_RUN=1 make acceptance-m3-b`, on either Mac, open and then remove the real `audit.jsonl` and make a socket in the real socket folder.

**Where.** #360 Concrete changes section 1 ("The tool list of the run" and the dry-run bullet); #368 Concrete changes (the `--real-profile` list and "The audit cut"); #352 "One audit file for each run"

**Fix.** In #360: the `tools/list` call always runs in a temporary root of its own (`LBA_TEST_ROOT=<mktemp>`, as test/investigate/toolsize.go:155-173 does), in a real run and in a dry run, so no sweep is needed. In #368: with `--real-profile` the runner sends no `tools/list` of its own to the release `lba` (take `tools.json` from the `tools/list` reply in `lba-out.jsonl` of the run, or from the tagged `lba` in a temporary root), does no sweep to `setup-audit.jsonl`, skips the "must not exist" check, and never moves or removes the real audit file. Add one criterion to #368: the real `audit.jsonl` has the same inode after the grid and only more lines. Add one to #360: a dry run with no `LBA_TEST_ROOT` in the environment leaves `~/Library/Application Support/lba/` unchanged.

### F43 (should-fix, check 6-state-transitions)

**Problem.** A grid that stopped and was resumed cannot meet the pass rule as written. #357, "The void rule": after `daemon_stayed` "the step goes on with `--resume` or fails". #357 condition 2: "the key `stopped` of each of the two list files is `null`, and `faults` is empty" (#364 condition 3: "A list file has `stopped` other than `null`" fails the step). But #352 never says that `--resume` sets `stopped` back to `null`: "It writes the same list file". And #352 lists "A daemon stays (step 6)" under "Chain faults", with "`faults` has one entry for each chain fault of 'Chain faults'". So after a signal the list file keeps `"stopped": "signal"`, and after a stray daemon it keeps `stopped` and one `faults` entry. Either the worker of #352 guesses the reset, or G-A and G-B fail after every resume that the issues allow.

**Where.** #352 "The list file of a grid" (`stopped`, `faults`, the `--resume` bullet) and "Chain faults"; #357 "The result of the gate" condition 2; #364 "The verdict of G-B" items 2 and 3

**Fix.** In #352: `--resume` sets `stopped` to `null` when it starts and sets it again only if it stops. A stray daemon is recorded only as `stopped: daemon_stayed` and in `voids`, not in `faults` (keep `faults` for the two count faults, which no resume repairs). Add to the resume criterion: after the resume, `jq '.stopped, (.faults | length)'` prints `null` and `0`.

### F44 (should-fix, check 6-state-transitions)

**Problem.** Ruling R13 is not carried into the pair run of T25. #352 defines one client for a session: `session.json` has "`client` (`pgid`, `pid`, `start`, `home`, and `cell`)", and "The handler stops the client group". #360 starts "both clients within 1 second" and makes "4 sessions or more" in one grid, and it has no word on `session.json`, on the signal handler, or on `clean`. So a SIGTERM or a crash in a pair run (G-B runs 10 hours or more) can leave the second client alive. A `claude -p` has no turn limit of its own (K4), so it holds oMLX or spends on the hosted model while the resume starts, and `clientrun clean` cannot find it.

**Where.** #360 Concrete changes section 3, "One pair run", steps 1 to 3; #352 "Signals and a crashed session"

**Fix.** In #360: for a pair run `session.json` holds a list `clients` with both entries (or #352 makes `client` a list from the start). The signal handler and `clean` stop both groups and run `stop` for both homes. Add one criterion: `kill -TERM` of `clientrun` in a pair run leaves no process of either client and no `lba mcp`.

### F45 (should-fix, check 6-state-transitions)

**Problem.** The void-against-fail rule of R3 leaves three cells of the run matrix with no class. (1) An HTTP 4xx after a served answer that is not a context or memory limit (401, 429 of the hosted API). #352 classes only "an HTTP 4xx status for a context limit or a memory limit" as `fail`, and "A connection error or an HTTP 5xx status after a served answer stays `void`". (2) How the runner knows that a 4xx is "for a context limit". #352 says "The exact error lines of each client and endpoint come from `spikes.md`", but no fact of H1 to H16 or K1 to K16 is assigned to record that line (K12 names the memory guard only as a risk). (3) The order of the time limit against the void tests. Step 5 says at the limit "The record then gets `result: "fail"` ... `cause: "model_error"`", and the void rule says a run is void "when the endpoint is down" or "when the Chrome of the session stops in the run". A client that retries against a dead endpoint or a dead Chrome until the limit fits both. A worker who takes `fail` in these cells puts harness faults into the rate.

**Where.** #352 "The void rule" and "One run" step 5; #349 row K12; #348 row H13

**Fix.** In #352: the void tests come before the time limit result (a run that timed out with no served answer, or whose Chrome died, is void). Each 4xx after a served answer that does not match a recorded context or memory text is `void` with `endpoint_failed`. Add to K12 of #349 and to H13 of #348: record the exact error line of a context or memory refusal when the spike meets one. Without a recorded line, the match is HTTP 400 or 413 from the endpoint of the cell.

### F46 (should-fix, check 6-state-transitions)

**Problem.** The transition of a chain row from `FAIL` to accepted has no named trigger. #354, #355, and #356: "the orchestrator writes the answer and its date ... into the key `accepted` of the row. The row then prints `SKIP <row id>: accepted ...`". #357 condition 4 reads "the key `rows` of its list file". The list file changes only when a grid evaluates the rows, and only #352 says that "`--resume` ... at its end ... evaluates the chain rows again". No issue tells the gate subagent to run a resume after the key is written, so the list file keeps `FAIL` and condition 4 fails, or the subagent reads the chain file in place of the list file.

**Where.** #357 "The result of the gate", condition 4; #354, #355, #356, the last bullet of Concrete changes; #352 "Chain rows" (`accepted`)

**Fix.** In #357 (and by reference in the three chain issues): after the orchestrator writes `accepted`, the gate subagent runs `clientrun grid --resume <list file>` in the step folder. With no open run it starts no session, evaluates the rows again, and writes `rows`. Add that line to part 12 of the form.

### F47 (should-fix, check 7-use-case-coverage)

**Problem.** UC7 trace is half done after ruling R9 (F30). R9 moved the `claude mcp add` half of UC7 to the real-profile run, and #368 now proves it: acceptance criterion of #368 '- [ ] UC7: the section has the command `claude mcp add --scope user lba -- "$PWD/lba" mcp`, the `claude mcp list` line, and the `start` and `end` audit lines of the `browser_status` call through that entry', and #349 Scope Out says '(#368 runs it, in step 7 of the person)'. But the registry and the gate table were not updated. Epic #371 registry: '| UC7 | As a Claude Code user, I add LBA with `claude mcp add`, so that each LBA tool reaches the model. | `in`, `M-A` | #349, #352 |'. Epic gate criteria: '| UC7 | Each LBA tool reaches the model. | UC | #349, #352, G-A |'. #368 '## Use cases served' lists only 'UC21', and its Proves line is 'Proves: UC21 (the real-profile part), T8 on the real profile and the release build'. Result: the UC7 row turns green after G-A in M-A, although #349 and #352 only use `--mcp-config` with `--strict-mcp-config` and the entry named in the use case (still 'No run of this entry with `lba` is recorded yet' at docs/DEV_SETUP.md:127 on origin/project/12) first runs in M-C. The issue that carries the UC7 criterion does not cite UC7, so the issue-to-UC trace and the UC-to-milestone tag (M-A) both disagree with the text.

**Where.** Epic #371 '## Use case registry' row UC7 and '## Gate criteria' row UC7; #368 '## Use cases served' and '## Proves'

**Fix.** Add #368 to the Issues column of UC7 and to 'Proved by' of the UC7 gate row together with G-C (for example '#349, #352, #368, G-A, G-C'), add 'UC7: the entry `claude mcp add`, in the real profile' to '## Use cases served' of #368, and change its Proves line to 'Proves: UC21 (the real-profile part), UC7 (the `claude mcp add` entry), T8 on the real profile and the release build'. Keep the tag M-A (the earliest part) and say in the row that the entry half closes in G-C.

### F48 (should-fix, check 11-gate-coverage)

**Problem.** G-B has no path for a chain row that fails for a cause of a model, although the epic says G-B fails "As G-A". The `accepted` data form of ruling R11 exists only for the JSON chain rows of M-A. The rows of CC4 and CC5 are commands in M3.md and have no such key. Several of them depend on a model with one run: `CC4-click` (both Sonnet cells must pass `t23-click-count`), `CC5-pass` and `CC5-both-roles` (each client must do all four steps as the actor). #371, Gate steps, G-A: "A chain row that fails: its chain issue halts and asks, and an accepted cause goes into the key `accepted` of the row." G-B: "As G-A." #364: "A low success rate of a model does not fail the step. The step fails on one of four things only: ... 2. A broken chain. A row of #362 or of #363 has another output than the expected one, or a row of the table \"T25\" reads `FAIL`". #363: "A pair run where the model did not do a step of the prompt has `pass: false` and the cause `model_error`. Then the chain is not proved for that pair, and #364 records it. It is not a pass." A rerun is allowed only for a reason of the harness, and a rerun of one grid in the step folder is forbidden. So one Sonnet miss ends a run of 10 hours or more as failed, with no halt-and-ask and no way on. #364 also does not say which pair runs the 5-row table "T25" reads: #363 says "The pair of record is the hosted pair", so a Qwen pair that fails for the model would fail the step under #364 as written.

**Where.** #371 `### Gate steps`, row G-B, column "On a failure" (same text in plan 7.3); #364 "The verdict of G-B", item 2, and the criterion "The table \"T25\" has 5 rows ... A `FAIL` fails the step"; #362 Test strategy ("A row with another output than the expected one fails the gate step"); #363 last Concrete change; #352 "Chain rows" ("The chain issues of M-B write their rows as commands ... and they add no file here")

**Fix.** Give G-B the same halt-and-ask as G-A, with a data form. Add a column "Accepted cause" (date and cause, written only by the orchestrator) to the sections CC4 and CC5 of M3.md. Change #364 verdict item 2 to: a row has the expected output, or an accepted cause with the dated answer of the person. Say in #362 and #363 that a row that fails for a cause of a model halts and asks. Say in #364 that the table "T25" and item 2 read the pair runs of record of the hosted pair, and that the lines of the Qwen pair are recorded and do not fail the step. Then the words "As G-A" of the epic and of plan 7.3 are true.

### F49 (should-fix, check 11-gate-coverage)

**Problem.** A resumed grid cannot meet the pass rule, because no text says what `--resume` does with the keys `stopped` and `faults` of the list file (`faults` is a name that the fix pass added). #352: the signal handler "writes the list file with `\"stopped\": \"signal\"`"; "`faults` has one entry for each chain fault of \"Chain faults\"", and that list has "A daemon stays (step 6)". #352 on `--resume`: "It writes the same list file, and at its end it evaluates the chain rows again over all runs of record of the file." Nothing sets `stopped` back to `null` or drops the fault of the run that is run again. #357: "The gate subagent finds the cause, and the step goes on with `--resume` or fails", but condition 2 is "the key `stopped` of each of the two list files is `null`, and `faults` is empty", and the live criterion wants `jq '.stopped, (.faults | length)'` to print `null` and `0`. #364 item 3 fails on "`stopped` other than `null`" and item 2 on "an entry in `faults`". So after a SIGINT or a `daemon_stayed` stop, the resume that #357 and #364 name as the way on leaves a list file that fails the step, or the worker of #352 guesses the rule.

**Where.** #352 "The list file of a grid (ruling R6)" (the `--resume` item) and "Signals and a crashed session"; #357 "The result of the gate", condition 2, and the live G-A criterion; #364 "The verdict of G-B", items 2 and 3, and the live G-B criterion

**Fix.** In #352, state the rule of `--resume`: at its start it sets `stopped` to `null`, and it removes each entry of `faults` whose `run` is a void try of a planned run that it runs again (or: a daemon that stays is recorded only in `stopped` and `voids`, and `faults` keeps only the two faults of a run of record). Add one clause to the list file criterion of #352: after the resume, `stopped` is `null` and `faults` has no entry of the cut run.

### F50 (should-fix, check 11-gate-coverage)

**Problem.** The criteria row UC7 names no step that runs `claude mcp add`. Ruling R9 put that entry into #368 (steps 6 and 7 of the person, in gate step G-C), and the epic row and the proof lines were not changed. #371, Gate criteria: "| UC7 | Each LBA tool reaches the model. | UC | #349, #352, G-A |". #349, Out: "The check of the entry `claude mcp add --scope user lba` ... in the real profile (#368 runs it, in step 7 of the person)". #352 uses `--mcp-config` with `--strict-mcp-config`. #368 has the criterion "UC7: the section has the command `claude mcp add --scope user lba -- \"$PWD/lba\" mcp` ...", but its lines read "- UC21: one report ..." and "Proves: UC21 (the real-profile part), T8 on the real profile and the release build". So the gate report of G-A marks UC7 ("I add LBA with `claude mcp add`") as passed before that entry ran one time, and no row sends a reader to G-C for it.

**Where.** #371 `## Gate criteria`, row UC7, and `## Use case registry`, row UC7 ("#349, #352"); #368 `## Use cases served` and `## Proves`

**Fix.** Epic: UC7 row "Proved by" becomes "#349, #352, #368, G-A, G-C", and the registry row gets #368. #368: add UC7 to "Use cases served" and to "Proves" ("UC7: the entry of `claude mcp add`, one call").

### F51 (defer, check 11-gate-coverage)

**Problem.** #364 names two writers of the record. Concrete changes: "The gate subagent fills the cells from the `record.json` files of the runs of record, as the list files name them." Test strategy: "The orchestrator is the only writer of the record." #357 has one rule: "the gate subagent stops, and the orchestrator writes the run of record into the form" and "The orchestrator is the only writer of the record." #362 and #363 say "#364 fills" the cells.

**Where.** #364 Concrete changes (the item on the new sections of `test/acceptance/M3.md`) against #364 Test strategy and #357 part 12

**Fix.** In #364, change "The gate subagent fills the cells" to "The gate subagent gives the numbers, and the orchestrator writes them into the cells", as in #357.


## Notes of each check

### Check 1-wire-trace

```
Result: the check does not pass yet. The LBA audit log and the test server log traces agree with the code. Four mismatches are on the client log side (Hermes stream-json, Claude Code stream-json), and all four fall between what a draft assumes and what the spikes H13, H14, and K5 are told to record.

Traces (assumed shape -> wire -> stored form). Code of record: origin/project/12; Hermes at ae2a81c (the checkout is at that revision).

1. MCP tool call, Hermes -> LBA. OK, with findings 1 and 2.
- Model sees `mcp__lba__<tool>` (`tools/mcp_tool_schema.py:163-184`). Eager: the model calls that name. Deferred (default; `should_activate` is true when any deferrable tool exists, `tools/tool_search.py:207-216`): the model calls `tool_call` with `{name, arguments}`.
- Wire to `lba mcp`: `tools/call` with the bare tool name and the arguments (the tee of A1 shows it).
- Stored by LBA: `{"event":"start","ts":<float s>,"id","client","client_path","tool","url","args":{masked}}` and `{"event":"end",...,"ms","code","method","masked","cdp"}` plus `rules`, `source`, `answer`, `joined`, `site` when set (`internal/audit/audit.go:33-66`).
- `client` is the `--client-name` value: the flag pins the name and `clientInfo` cannot change it (`internal/daemon/identity.go:58`, `:86-98`; `internal/config/config.go:70`). So `--client-name <cell>` gives `"client":"<cell>"` for both clients, as A5 and B3 assume.
- Stored by Hermes (`client.log`): `{"type":"tool_use","name","tool_call_id","input","timestamp"}` and `{"type":"tool_result","name","output"(at most 5,000 chars),"duration_ms","is_error"}`; the last line is `{"type":"result","exit_code","text","tokens":{input,output,total,cache_read,cache_write},"duration_ms"}` (`hermes_cli/stream_json.py`).
- The flags `chat -Q -q`, `-t`, `--format stream-json`, `--run-budget`, and `--max-turns` exist (`hermes_cli/_parser.py:242-305`).

2. MCP tool result, LBA -> client. OK at the LBA end.
- LBA sends one text block of JSON. Success: `{"events":[],"browser":{},"tab_id","page":{...,"items"},"result":{...,"page_changed"}}`. Failure: `{"events","code","message","fix","source","page"?,"browser"?}` with `isError: true` (`internal/daemon/result.go:100-121`, `:194-213`).
- B4's path `result.page_changed` is right. The items of an `act` are at `page.items` (`extension/src/tools/act.ts:246-249`), not under `result`; B4 names no path, so this is a note for the worker.
- Hermes stores it as `output: "{\"result\": \"<escaped block>\"}"`, cut at 5,000 characters (finding 1).

3. Model endpoints. Left to the spikes, with findings 3 and 4.
- The oMLX source is not on this mount (only `~/.omlx` data), so `/v1/messages`, the `Anthropic Messages request: model=` line, and the prompt-size line are not traced here. K12, K13, and H14 are assigned to them.
- Claude Code stream shapes (`system/init`, `assistant.message.model`, `usage`, `result`) are not in any repository here; K2, K5, and K13 are assigned to them.
- A local server can echo the asked model id in its response. The wrong-model runs of H13 and K13 are the only guard, so their result should decide \"source\" or \"no source\".

4. LBA audit line -> counter A4. OK.
- `auditcount` reads with `audit.Head`, `audit.Start`, and `audit.End`, the types that write the line.
- Checked on `test/acceptance/m2/testdata/cc1/pass/audit.jsonl`: 11 `start`, 11 `end`, codes `ok` 10 and `use_type_secret` 1, client `cc1-input`, tools `tab_open` 1, `read_page` 5, `act` 5. This equals the A4 criterion.
- The loop key is sha256 of the tool and the raw canonical args (`internal/daemon/loop.go:258-260`); a refused call does not add; a success resets (`:229-247`); an unknown tool gets `bad_args`.
- The mask is as A4 says: only `log: true` fields keep a value, an unknown tool has `"***"` args, and the tool name is masked when it is not a plain key (`internal/daemon/auditmask.go:88-126`). A line over 4,096 bytes is cut and has `truncated: true` (`audit.go:30`, `:120-128`), which A4 handles as `proven: false`.
- `probe --client-name` sets `clientInfo.name`, so the A4 baseline gives `"clients":["t9-base"]`. The call list form `[{"call","args"}]` is the form of `test/probe/list.go:29-40`.

5. Page report -> test server log -> task check. OK.
- Page: `fetch(\"/204?page=..&ev=..&id=..&trusted=..&v=..&n=..\")` (`test/pages/m2/nav.html:13-39`), or a form `POST`.
- Stored: `{"time":RFC3339 (whole seconds),"method","host","path","sec_fetch_user","sec_fetch_site","referer","form"?}`; `form` only for a `POST` with `application/x-www-form-urlencoded`, first value of each field (`test/server/main.go:57-66`, `:90-110`, `:215`). A `URLSearchParams` body and a plain HTML form both give that type.
- Check: `match` reads `host`, `form.<field>`, or a query key of `path` (`test/gate/gaterun/logs.go:243`; `test/README.md:230`, `:992`). The A3 checks (`form.answer`, `trusted`, `id`, `v`) use only these places.
- The port line `listening on http://<addr>` is at `test/server/main.go:445`, as A5 says.

Not run: no Chrome, no client, no model, no make target. `/Volumes/cleo/playwrite/proxy/audit.jsonl` was not opened.
```

### Check 2-reference-checklist

```
Verdict: the check does not pass yet. The checklist is below; 7 gaps are not filed and not deferred in the issue set (1 blocker, 6 should-fix), and 3 are proposed as deferred entries.

Checklist of a mature evaluation harness for agents, scored against the 23 drafts (2 = covered, 1 = partly, 0 = missing):

1. Success from ground truth and not from the model text: 2. UC3, D18, A5 step 8, row `T8-false-done`, `TestWrongCheckFailsTheRun`.
2. Baseline with no model: 2. Gate step ROWS with `gaterun`, and the cell `baseline` for T9.
3. Infrastructure failures apart from model failures: 2. `void` with five reasons, not in a rate, repeated 2 times; `client_stopped` apart from pass and fail.
4. Isolation between runs: 1. New client home, new `lba mcp`, one audit file, the `daemon_stayed` stop. Missing: the working directory of the client (finding 1), and the tabs of earlier runs (finding 10).
5. Same prompt and same tool surface for each cell: 1. D19, `-t lba`, `--tools ""`, `--strict-mcp-config`, A6 tool compare. Broken by the context files of the cwd (finding 1).
6. Pinned client version: 1. Hermes `ae2a81c` is held; Claude Code, Chrome, and oMLX are only recorded (finding 4).
7. Pinned model version: 1. Ids and `model_served` (CC2); the exact compare can fail on the served form, and no snapshot id is in the report (finding 3).
8. Sampling settings pinned and recorded: 0 (finding 2).
9. Seeds and run-to-run variance: 1. No seed is possible for the hosted model; run counts are a decision (D22); no statement of spread (finding 9, defer).
10. Resumable runs and a clear run of record: 0 (finding 5).
11. Time accounting: 2. `seconds`, time limits by cell (D11), gate step times.
12. Cost and token accounting: 0 (finding 8, defer).
13. Raw logs kept: 1. The run folder has five files for each run; the place is not durable and has no keep rule (finding 6).
14. Privacy of logs: 2. `pass_env` is never written, key scans in A1, A2, and A5, the audit cut of C1 by client and time, no page text outside `test/pages/`, the stand-in audit file is not read.
15. Reproducible commands: 2. Make targets for each gate step, `GATE_DRY_RUN`, the commands in `spikes.md`.
16. Credentials for each cell: 1. Hermes has a decision marker; Claude Code with a new home has no branch (finding 7).
17. Self-test of the harness: 2. The one test of A5, the dry runs, the folders made by hand in B4.
18. Failure causes: 2. `user_step`, `missing_action`, `model_error` in a fixed order (B3, CC4).
19. Environment record: 1. Commit, date, Mac, Chrome, oMLX, clients in the head text of A7; G-B and G-C have no line of their own (in finding 4).
20. Machine state in a run: 2. `gate-awake`, the preflight, idle and unlocked (D26), no other work on oMLX.
21. No client-specific product code: 2. Each draft has the `git diff --stat` criterion; `--client-name` is config.

Evidence that was read: `/Volumes/cleo/hermes/src/hermes-agent/agent/prompt_builder.py:1621-1699` (context files from the cwd); `/Volumes/cleo/.omlx/model_settings.json` (the 4bit entry has no sampling keys; no key value was read or quoted); `test/gate/README.md` on origin/project/12 (the default `LBA_GATE_OUT` under `$TMPDIR`); `extension/src/grants.ts` on origin/project/12 (kept answers are per client, key, and call, so the three RETRY runs do not share one). Not verified: the form of the model id that the hosted API returns for `claude-sonnet-5-5`, and whether a new `CLAUDE_CONFIG_DIR` keeps the Claude Code login; both findings are written as conditions.
```

### Check 3-producer-consumer

```
Verdict: the check does not pass yet. Closure holds for most artifacts, with 9 should-fix gaps and 1 defer. No blocker.

Method: I read the whole plan and all 23 drafts, and traced each shared name of plan 7.4 in both directions. I checked the product-side producers on origin/project/12 at 059a030 and the Hermes checkout at ae2a81c.

Verified in code (no finding):
- Page reports that the T23, T25, RETRY, and CC6 checks read exist with the same ids and keys: m22/counter (add, add-ten, v), m22/buy (buy, order-form submit, mousedown, keydown), m22/download (Report B to report-attachment.txt, Report C with the 3 s redirect to report-redirect.txt), m22/captcha-turnstile (key 3x..FF), m2/click, keys, dialog, drag, offscreen, long, nav_target (v=via), blank, frame_top (frame on localhost), m22/frame-top, m22/redirect (?to=).
- Server log line keys: time, method, host, path, form.
- Audit keys: ts, id, client, client_path, tool, args, ms, code, rules, source, answer (once, session, always, decline, kept), joined, site.
- Codes and events: protected_action_declined, user_has_control, site_not_allowed, repeated_failure, download_pending, captcha_detected.
- Spec 17.4: a kept allow of a protected prompt and a kept decline exist, so the classes of `retry_class` and the rows M3-window-in and M3-window-out have a producer.
- gaterun: the row form has client `flags`, `expect.code` / `source` / `has`, `no_wait`, `wait for: ms`, and the references $base, $fresh, $port. `gaterun seed --bin --port --pid` exists. The record name M2.2.md is fixed today, as A3 says.
- probe: `--calls` and `--client-name`. lba: `--client-name` and `--screenshots`.
- Makefile: gate-awake, gate-preflight, gate-run-tools (depends on gate-tools), gate-lba, investigate-tool.
- Group titles: `agent · <name>` and `disconnected · <name>`.
- Hermes flags: `--format stream-json`, `--run-budget`, `--max-turns`, `--oneshot`.

Closure matrix (artifact: producer to readers):
- base.md, ANCHOR lines, `make m3-base`: A0 to A3, A6, all drafts. OK.
- spikes.md facts: H2, H6, H7, H8, H12, H13, H14, K2, K3, K5, K6, K9, K10, K11, K12, K13, K14 to A5. H5, H6, K2, K10 to A6. H10, K6, H14, K5 to B3 and B4. H3, H4, K7, K8, H5, K6 to C2. Gaps: findings 4, 5, and 10. Facts with no named reader, harmless: H9 (the Hermes repeat guard) and K4 (`--max-turns`).
- Task file keys, check forms, references: A3 to A5 (reader), B1, B2, B3, B4. `needs` to B3. `answers` and `tool_timeout_s`: B3 to B1, B4, with the A5 reader knowing them from the start. OK.
- auditcount keys: A4 to A5 (calls, loops, bad_args, repeated_failure, t9.signature, t9.tool, t9.next) and A7 (loops_unproven). Keys with no reader, diagnostic only: ends, open, orphans, clients, codes, tools, loop_runs.
- Cell table and client templates: A5 to A6, CC1 to CC3, A7, B3, B4, C1. Gap: finding 2.
- record.json keys: A5 (B3 for cause, B4 for result_bytes and context_tokens) to A7, CC1 to CC5, B5, C1, C3. Gap: finding 6.
- Chain rows and expect forms: A5 (form) and CC1 to CC3 (rows) to the grids of A7. Each of record, same, report, t9, and min_calls has a user. Gap: finding 1.
- Run folder files: tools.json to B3 cause. answers.jsonl to B4, CC5, CC6. groups.jsonl and audit-pair.jsonl to t25-verdict.json to CC5 and B5. measures.json to B5 and CC6. Gaps: findings 3 and 9.
- Page report keys `t` and `dom`: B1 and B2 (and B4 for the T8 pages) to B4. OK. B4 does not block on B1 or B2, but it needs only the names.
- Rows folder and `make acceptance-m3-rows`: A3, with rows from B1, B2, CC6, to the targets of A7 and B5 and to CC6. OK.
- Make targets: m3-base (A0), acceptance-m3-rows (A3), -a (A7), -b (B5), -c (C1). Each gate step of plan 7.3 has a draft that runs it.
- M3.md sections: A6, A7, CC4, CC5, B5, CC6, C1, C3. Readers B6 (decisions), C2 (bars), C3 (failure tables). Gap: finding 7.
- Decision markers: each has a writer section and a reader (B5 to B6, A7 and B5 to C2, C1).
- Blocked-by: each reader has its producer in its chain, but for A2 on H8 of A1 (finding 8).

Not reported, by the project facts: no stage issues, no Target stage, no Chain blocks, no flags, and nothing about main against origin/project/12.

Files: /Volumes/cleo/browser_agent/docs/M3_PROJECT_PLAN.md, /Volumes/cleo/browser_agent/docs/M3_ISSUE_DRAFTS.md.
```

### Check 4-usability

```
Verdict: does not pass as written. One blocker (decision timing), three should-fix, one defer.

Consumer: one person, the author (an engineer). So enablement and a feedback loop are optional by the check; discovery and "can act on it" apply.

Deliverable matrix:
- Report test/acceptance/M3.md (A7, A6, CC4, CC5, B5, CC6, C1, C3). Discovery: fine, C2 names it in CLAUDE.md, test/README.md, and spec sections 10 and 13. Readable: fine, summary tables and definitions are in A7. Act: see finding 1.
- Decision t8_pass_bars. Asked: no step (finding 1). Data: A7 parts 5 to 7 are sufficient once a step exists.
- Decisions join_window_ms, act_items, pointer_timings, quiet_period_ms, t23_pass_bars. Asked: B5 DECIDE step, with the table "Measured values" and proposed values in front of the person; good, except that the marker placement makes the orchestrator ask before the run (finding 1).
- Decision hermes_hosted_credential. Asked before A1, the right time. Answer form and the hand step are missing (finding 4).
- Decision real_profile_tasks. Asked when C1 unblocks, the right time. No options or cost shown (finding 5).
- Real-profile run C1. Steps exist but are incomplete (findings 2, 3, 5).
- Findings issues C3. Discovery: fine: label `m3-finding`, board P13, full links in the column "Issue" and in "Scope for M4"; the person decides the M4 scope from one list. No finding.

Checked against origin/project/12 and found correct: the prompt buttons "Always allow" and "Decline" (extension/src/prompt_kinds_view.ts:117-118); the block "Sites" with Remove (panel_view.ts:214-221, perm_store.ts:16); "A saved answer holds for every client on this computer." (spec 17.4); `tab_open` and `navigate` check the site of their target URL, so the prompt does show at the first call (checks/pipeline.ts:63-65); the audit path of a release build (internal/paths/paths.go); the DEV_SETUP headings "Load unpacked", "Register the program", "MCP client entry".

Seen but outside this check: A7 Context says "The plan gives it 3 to 5 hours", plan 7.3 says 4 to 6. B5 says "The gate subagent fills the cells" and also "The orchestrator is the only writer of the record".
```

### Check 5-second-order

```
Verdict: the check does not pass. The plan has no record that the person confirmed the implications of D1 to D27, and 10 implications are not handled in the drafts (9 should-fix or blocker, 1 defer).

Evidence read: the plan, all 23 drafts, and on origin/project/12 (059a030) extension/src/group.ts, extension/src/handover.ts, internal/paths/paths.go, internal/paths/testroot_lbatest.go, test/gate/scratch/prepare.go, the Makefile, test/gate/README.md; /Volumes/cleo/hermes (checkout HEAD ae2a81c, old venv is an editable install); the project-orc skill (cap of 4 workers). Nothing was run or edited.

Decision matrix (implications; H = handled in the drafts, F = finding, C = confirm with the person):
- D1 scratch Chrome, seeded answers. (a) No prompt in T8/T23, so UC16 needs its own task: H (B4 `retry-buy`). (b) One Chrome for a whole grid keeps orphan groups and tabs: F. (c) A model that leaves loopback meets a site prompt with no answer and ends at the time limit as `model_error`: C.
- D2 new runner. (a) Second runner needs its one test: H (A5). (b) AX code shared with `gaterun`: H (B3 `axtree`).
- D3/D24 record and templates in the repository. (a) Evidence stays on the gate Mac only: H (A7 head text). (b) No credential in a file: H (`pass_env`).
- D4 counts from the audit file. (a) One file for each run by a move: H. (b) T25 and real profile need a cut: H. (c) Real-profile socket check not adapted: F.
- D5/D21 spikes and T9 shape. (a) No shape reaches LBA: H (halt, `client_stopped`). (b) Model changes the call each run: H (CC3 halt).
- D6/D23 missing actions. (a) File panel can open: H (B3 cleanup). (b) Canvas is `missing_action` only because screenshots are off: H (B1 says so).
- D7 `uidrive` answers. (a) Needs grants and focus on the remote Mac: H for a gate step, F for parallel issues. (b) Failed click makes a void: H.
- D8/D9 loop and fake call: H (A4 limit, A5).
- D10 modes. (a) T8 is 60 runs (50 with 3 cells): H. (b) Worst case time: G-A about 11 hours (34 Qwen runs at 15 minutes, 34 Sonnet runs at 5), G-B about 20 hours, each before void repeats, against 4 to 6 and 10 hours in plan 7.3: C. A7 also says '3 to 5 hours' where plan 7.3 says '4 to 6'. (c) Display hold for the whole make: H (`gate-awake`).
- D11 time limits. (a) Task override is one number for both models: F (`t23-captcha-away`). (b) Hermes `--run-budget` equals the runner limit, so `timed_out` can read false at the limit: C.
- D12 only constants. (a) Bars of T8/T23 are measured with the first values, and G-C and the product run the final values; C1's compare with A7 mixes both: C. (b) An unpacked extension that is already loaded in the real profile needs a reload after `make build`; C1 step 1 does not say so: C. (c) M2.2 rows that state the number: H (B6, CC6).
- D13 remote Mac. (a) Where project-orc runs: F. (b) Parallel live steps on one Mac: F. (c) 'Real profile' means the Chrome profile on the remote Mac: C.
- D14 Qwen 4bit. Served id proves no quantization: H (CC2 out of scope).
- D15 Sonnet 5.5 hosted. (a) Id form and equality: F. (b) Claude Code credential with a new home, and cost: F.
- D16 Qwen cell may be impossible. (a) 3 cells: H in A5, A6, A7, CC1 to CC3, B3, B5, CC5, C2. B1 and B2 dry-run criteria still say 'each of the 4 cells' (a worker reads `skip`; no finding). (b) 'Possible' in the spike and void in the grid: F.
- D17 T25 real clients. Stale group headers: F.
- D18/D19 answer form and one prompt: H.
- D20 Hermes revision: F (defer).
- D22 one run of each T23 task. A void try adds records: F.
- D25 deferred features: H (C3).
- D26 idle, no terminal UI. The orchestrator itself is a terminal app on that Mac: C (the focus guard and `activate` cover a click).
- D27 assumed base. `main` differs: H (A0 halts and asks, changes nothing).
- 5.2 rule 1: H on scratch, F on the real profile. Rule 2: H, narrowed by B3. Rule 3: F (no end state; void records in the `jq` rows; no resume). Rule 4: H.

Checked and dropped: a handover alert does not outlive its client (`handover.ts:111-115` ends it at `client_gone`); the B6 constants reach the gate Chrome (`gate-run-tools` runs `build`).
```

### Check 6-state-transitions

```
Verdict: the check does not pass as written. The plan has no state x transition matrix; the matrix is below. 4 should-fix, 1 defer. Evidence is from origin/project/12 at 059a030.

MATRIX 1, one run of clientrun (state -> transition: draft; verdict)
- none -> session setup (prepare, ext, register, server, pin, start, ready, pair, seed): A5 session steps 1-9; live criterion "three SEED lines". OK. `prepare` makes a clean home and root each session (test/gate/README.md), so the pairing and the seed never carry over between grids.
- setup -> client start (new home, new `lba mcp`, audit file absent, no live socket): A5 "One audit file", One run 2-4. OK.
- client start -> fails to start / no prompt sent: void `client_failed`, A5 void rule. No criterion (finding 5).
- running -> client exits: A5 steps 6-10. OK.
- running -> time limit: A5 step 5, criterion with `time_limit_s` 5; B3 puts `user_step` first. OK.
- running -> endpoint error: void `endpoint_failed`, repeat 2 times; A5 criterion. OK.
- running -> Chrome stops: void `chrome_failed`, restart with steps 6-7. No criterion (finding 5).
- running -> runner interrupted: no draft (finding 4).
- ended -> `stop` -> no socket: A5 step 6, criterion. OK.
- ended -> socket stays: void `daemon_stayed`, grid stops, exit 1; A5 criterion. Terminal. Recovery is a rerun of the step; the stray gateway is bounded by `--run-budget`, and `scratch stop --pass` removes the root. Acceptable.
- ended -> check, count, record: A5 steps 7-10, test `TestWrongCheckFailsTheRun`, CC1. OK.
- record -> `model_served` differs or no source: void `model_mismatch`; CC2 with the wrong-model run. OK.
- T9 with no end line: `client_stopped` or `fail`; A5, CC3 negative criterion. OK.

MATRIX 2, the grid
- void -> repeat (at most 2, new run_id, void records kept): A5. The rows of CC4 and CC5 count the void records (finding 2).
- third void -> `VOID` line, exit 1: A5, A7, B5. OK.
- `daemon_stayed` -> stop at once: A5. OK.
- stopped grid -> resume or rerun: no draft; records of two grids mix in `$LBA_GATE_OUT/m3/` (finding 2).
- T8 fails -> T9 still runs: A7 recipe and criterion. OK. The same for the loop of B5.
- cell with `skip`: `SKIP` lines; A5, CC1-CC3, B3. OK.

MATRIX 3, browser state between runs of one session (seam with extension code)
- loop counts: in memory of one daemon (internal/daemon/loop.go, `d.loop`); a new daemon for each run. OK, guarded by `daemon_stayed`.
- grants and kept declines: keyed by client, prompt key, and call; dropped at `client_gone` (extension/src/grants.ts:6, `dropClientGrants`; prompt_router.ts `withdrawClient`). No carry-over between the 3 RETRY runs or the pair runs. OK.
- open site and protected prompts: go at `client_gone` (prompt_router.ts:325-349). OK.
- handover of `t23-captcha-away`: ends at `client_gone` (handover.ts:111-117), so no stale "Done" for the watcher. OK.
- held download: outlives `client_gone` (downloads.ts:698 `keepAtClientGone`); B3 cleanup clicks Decline and clears Downloads. OK.
- site answers of the seed: `site_always` in `chrome.storage.local`, for all clients. OK.
- orphan groups and tabs: stay, never reused (spec :166, :1230). No draft closes them. Breaks the T25 verdict (finding 1). In the other grids it is only load: up to about 100 groups in one window in the T23 grid.

MATRIX 4, T25 pair
- both start within 1 s; one ends before the other starts -> void `client_failed`: B3 step 3. OK.
- shared audit file -> split by `client`: B3 step 6, CC5-tags, CC5-no-mix. OK.
- first client ends -> label `disconnected`: B3, CC5-disconnected; false pass from pair 2 on (finding 1).
- per-client stray check while the other daemon lives: B3 says "after both ended"; the command line of a daemon has `--client-name <cell>`, so a worker can tell them apart. OK.

MATRIX 5, real profile (C1)
- before: build, register, load unpacked, paired: C1 steps. OK.
- first call -> site prompt -> person answers: C1. OK.
- audit cut by `client` and `ts`: C1. OK.
- stray daemon check: not defined for the real socket folder (finding 3).
- after: site answer removed; orphan groups and an aborted run not covered (finding 3).

Seam check run on origin/project/12: test/gate/scratch (prepare, start, stop, watch, procs), test/gate/gaterun/seed.go and main.go, internal/paths (paths.go, testroot_lbatest.go), internal/daemon/loop.go, extension/src grants.ts, prompt_router.ts, handover.ts, downloads.ts, group.ts, store.ts. `uidrive` and `lba register`: read through test/gate/README.md and m1_chrome.sh:548-568 only.

Small seam, no finding: the `tools/list` daemon of B3 ("before the client starts") creates `$LBA_TEST_ROOT/state/audit.jsonl`, and A5 wants the file absent before a run. The worker of B3 must send it before the audit check of step 3, or in a temporary root as test/investigate/toolsize.go:155 does.

Lifecycle test: no single issue walks the loop. The live criteria of A5 (baseline, time limit, endpoint void, `daemon_stayed`, no socket, `scratch stop --pass`), CC5, and C1 take its place by the form of this project. The cells with no run are in findings 4 and 5.

Files: /Volumes/cleo/browser_agent/docs/M3_PROJECT_PLAN.md, /Volumes/cleo/browser_agent/docs/M3_ISSUE_DRAFTS.md.
```

### Check 7-use-case-coverage

```
Verdict: does not pass yet. Three should-fix findings, no blocker. No uncovered in-scope UC, no UC-less draft, no milestone mismatch.

UC -> drafts (owner of the end-to-end claim in capitals; gate step that runs it)
- UC1 A5; CC1; G-A
- UC2 A3; CC1; G-A
- UC3 A3 (row T8-false-done), A5 (TestWrongCheckFailsTheRun); CC1; ROWS, G-A
- UC4 A4; CC1 (calls = start lines); G-A
- UC5 A5 (single hop: live criterion with time_limit_s 5); G-A. No criterion shows the grid going on after a timeout; not reported, the grid of G-A shows it.
- UC6 A1 (H5, H6), A5 (record `mode`), A6 (eager rows, Dropped 0); G-A through A7's block on A6. A6 does not list UC6/UC7 in "Use cases served" though it proves the "drops none" half; cosmetic.
- UC7 A2 (K2), A5, A6; G-A. Entry path `claude mcp add` unowned: finding 1.
- UC8 A1 (H5), A6; before G-A
- UC9 A6; before G-A. Source fact missing: finding 2.
- UC10 A7; CC1 (one task), CC2 (served model); G-A
- UC11 A1 (H8), A2 (K9), A3, A4; CC3; A7; G-A
- UC12 B1; B5 (14 category rows, sum rule); G-B. No chain draft of its own: the hops are those of CC1, the failure side is CC4, and the acceptance draft B5 owns the per-category claim with a live criterion. Accepted under project fact 2.
- UC13 B3; CC4; B5; G-B
- UC14 B1 (t23-captcha-away), B3; CC4; B5; G-B. `hand_over` and `wait_for` `until: user_done` exist on origin/project/12 (internal/daemon/tools.go:185, variants.go:124).
- UC15 B2 (rows B2-*); B5 (section "Harder set", one record per task and cell); ROWS, G-B
- UC16 A1 (H10), B4 (retry-buy); B5; B6; CC6 (M3-window-in/out, Hermes retry run); G-B, ROWS
- UC17 B4; B5; B6; CC6 (M3-items)
- UC18 B2 (two miss pages), B4; B5; B6; CC6 (M3-quiet, conditional)
- UC19 B4; B5; B6; CC6 (M3-pointer, conditional)
- UC20 B4; B5 (row "Largest context size, local model"); G-B. Single hop (client log to record).
- UC21 A7 and B5 (the tables and both pass-bar markers), C1 (real-profile table), C2 (bars into the spec); G-C
- UC22 C3; C2 adds the "no client-specific code" diff line to spec section 13
- UC23 B3; CC5; B5; G-B

Draft -> UCs: all 23 drafts cite a UC or an "infrastructure for" line (A0: infrastructure for UC1 to UC23 via TBD-1, 2, 3, 4, 7, 8). No scope creep found. C1 (real-profile run) hangs on UC21 only; the registry has no UC for the real-profile run and no smoke tags (TBD-6, by the project note not a finding).

UC -> milestone: each UC has one tag (M-A UC1-11; M-B UC12-20, UC23; M-C UC21, UC22). Column MS of plan 7.1 equals the earliest milestone of the served UCs for every draft (A0-A7, CC1-CC3: M-A; B1-B6, CC4-CC6: M-B; C1-C3: M-C). A1's infrastructure line for UC16 (M-B) does not move it. The drafts carry no `**Milestone:**` line; the MS column stands for it in this project's form.

Chain claims: CC1 to CC6 each have exactly one chain draft, and each is run by a gate step (CC1-3 in G-A, CC4-5 in G-B, CC6 in ROWS plus one Hermes run). No claim without a gate step or acceptance draft.

Milestone exits: M-A -> A7; M-B -> B5 (with the DECIDE step); M-C -> C1, C2, C3.

Deferred: plan 2.6 has two items and D25 a third group; no epic body exists to check them against (finding 3).

Files read: /Volumes/cleo/browser_agent/docs/M3_PROJECT_PLAN.md, /Volumes/cleo/browser_agent/docs/M3_ISSUE_DRAFTS.md, /Volumes/cleo/browser_agent/docs/M2.2_PROJECT_PLAN.md (epic rule), origin/project/12:docs/DEV_SETUP.md, origin/project/12:BROWSER_AGENT_SPEC.md (T23, pass bars, section 13 item 3), origin/project/12:internal/daemon/tools.go and variants.go; epic #276 body (read only).
```

### Check 8-chain-conduction

```
Verdict: the check does not pass. CC1, CC4, CC5, and CC6 conduct on paper; CC2 has one unconducted hop (Hermes), and CC2, CC3, CC1 each have one hand-off mismatch. Every claim has exactly one chain draft (CC1..CC6), and every hop has an owning draft.

Code checked on origin/project/12 at 059a030: `--client-name` (internal/config/config.go:70), loop breaker (loop.go:25, :229-248: a refused call returns `repeated_failure` again and a success resets), audit keys `client`, `rules`, `source`, `answer`, `joined`, `site` (audit.go:34-65), `answerKept` (promptwait.go:49), `KEEP_MS` and per-client kept answers (grants.ts:16, :92), `ACT_ITEMS` read at act.ts:237, group titles (group.ts:47, :55), `form` log key and `/204` (test/server/main.go:65, :90-110, :235), `gaterun seed`, `$fresh`, row forms of `CC9-expiry`, `gate-run-tools: build` (the extension is rebuilt by every make gate target). Hermes at ae2a81c: `--format stream-json`, `--run-budget`, `--max-turns` exist (hermes_cli/_parser.py:277-305).

Hop tables (value; reading line in the planned code; hands on; owner).

CC1, value `calls`:
1. Task prompt -> client argv: A5 template `$prompt` in `argv`; A5 (data A3).
2. Client -> `lba mcp`: template LBA entry `["mcp","--client-name","$cell"]` with `LBA_TEST_ROOT`; A5 (facts H2, K2).
3. Daemon -> audit `start` line: existing code; file moved to `$run/audit.jsonl` (A5 step 7).
4. Audit -> counter: A4 `Count` counts `start` lines into `calls`.
5. Counter -> record: A5 step 9 \"take `calls`\"; chain fault if `calls` is 0 with a held check.
6. Page -> server log -> check: A3 `form2.html` POST; A5 step 8 `report` check on `form.<field>`; CC1 row `expect.report`.
7. Record -> report: A7 T8 table column \"Calls\", copied by the orchestrator by hand (no generator; not a finding).
Gate: G-A (`clientrun grid --test T8` prints the CC1 rows). Weak point: finding 4.

CC2, value `model_served`:
1. Cell `model` -> client config: A5 `$model` in `--model` (Claude) and `model.default` (Hermes).
2. Endpoint response -> `client.log`: Claude `message.model` (K13, to confirm). Hermes: UNCONDUCTED, finding 1.
3. `client.log` -> record: A5 template key `served`; void `model_mismatch` on a difference. Finding 2.
4. Record -> rows and report: CC2 `expect.same`; A7 table head \"Model served\".
Gate: G-A.

CC3, value `repeated_failure` and `t9_next`:
1. Shape -> prompt: A3 `t9.json`; cell `t9_task` from H8/K9 (A5).
2. Client check -> daemon: variants.go:59-63 gives `bad_args`; loop.go:229 gives `repeated_failure`.
3. Audit -> counter: A4 `t9` block (`signature`, `next`).
4. Counter -> record: A5 check `t9` reads `t9.signature`/`t9.tool`; `t9_next` = `t9.next`; `client_stopped` from `client.log` (H14, K5).
5. Record -> rows and report: CC3 rows; A7 T9 table. Finding 3.
Gate: G-A.

CC4, value `cause`:
1. Task `needs`: B1 `t23.json`.
2. `needs` against tool list: B3 section 1 reads `tools.json` (`tools/list`) and the `action` enum (tools.go:147).
3. Audit sign: B3 rule 1 reads `hand_over` start, `user_has_control` end, `wait_for` `until: user_done` (tools.go:179, log: true).
4. Cause -> record: B3 sets `cause` on `result: fail`.
5. Record -> report: CC4 jq rows; B5 \"T23 failures\".
Gate: G-B. Small note, no finding: the `CC4-file` and `CC4-captcha` jq commands also select void records of a repeated run, so \"Two entries\" can read three; add `select(.result != \"void\")`.

CC5, value the two `client` tags:
1. Template `--client-name <cell>`: A5.
2. Daemon -> audit `client` and group title: existing code.
3. Shared audit -> split: B3 section 3 step 6 splits `audit-pair.jsonl` by `client`.
4. Window -> `groups.jsonl`: B3 step 5 (`agent · <name>`, `disconnected · <name>`).
5. Verdict -> rows -> report: B3 `t25-verdict.json`; CC5 rows; B5 \"T25\".
Gate: G-B. Dependency to watch, no finding: `download_held` reads a tool result text from `client.log` (H14, K5), and B3 has no rule for \"not logged\".

CC6, value `W` (`KEEP_MS`) and `N` (`ACT_ITEMS`):
1. Decision line in `test/acceptance/M3.md`: B5 writes, B6 reads (\"Read the four decisions\").
2. Constant: B6 edits grants.ts:16 and act.ts:40; read at grants.ts:92 and act.ts:237.
3. Built extension: `make acceptance-m3-rows` -> `gate-run-tools` -> `build` (tsc).
4. Behavior: CC6 rows `M3-window-in`, `M3-window-out`, `M3-items`, with `W` and `N` taken from the decision and not from the constant.
5. Evidence: `check audit` (`answer: kept`), `check ax`, `check report`; \"Value rows\" in M3.md.
Gate: `make acceptance-m3-rows` in wave 10. Note: the one Hermes run of CC6 is a direct `clientrun run`, which copies `extension/` and does not build; run it after the make target. Upstream weak point: finding 5.

Left to the spikes and not reported: the exact Claude Code flags (`--verbose` with stream-json, K2), the credential of Claude Code under a new `CLAUDE_CONFIG_DIR` (K14; A5 has no rule if the answer is \"no credential\", and the plan has no decision marker for it), and how an LBA call appears in the Hermes stream in deferred mode (the `tool_use` name may be the bridge tool and not `mcp__lba__*`; H14).
```

### Check 9-library-edges

```
Result: no blocker. One real missing edge (B3 -> B1), one soft edge (B4 -> B1), one understated package surface (axtree). Re-pin: not applicable (one repository). Bundling: each shared package is one issue (auditcount = A4, clientrun base = A5, gaterun flags = A3, axtree = B3), so no consumer unblocks on a subset.

Edge matrix (surface used -> provider -> in Blocked by, directly or through the closure):
- test/gate/auditcount (`Count(path, client)`, binary, keys `calls/loops/bad_args/repeated_failure/t9.*`): A5 imports -> A4 direct. A7, CC1, CC3, B3 (`--client` split), B5, C1 (reads the cut), C2 -> A4 through A5. OK. A4's imports exist on origin/project/12: `audit.Head/Start/End`, `EventStart/EventEnd`, `CodeOK` (`internal/audit/audit.go:24-51`).
- test/gate/clientrun (run/grid, cells.json, templates, record.json, chain row form, `--cells`, ANSWER dry line, strict reader that knows `answers` and `tool_timeout_s`): A6, CC1, CC2, CC3 -> A5 direct. A7 -> through A6/CC1-3. B1, B2 (dry run of T23/HARD) -> through A7. B3, B4, C1 extend it; each has the earlier extender in its closure (B4 -> B3 direct; C1 -> CC6 -> B6 -> B5 -> B3, B4). CC4 -> B3 direct, CC5 -> B3 direct, CC6 (`retry-buy`, `measures.json`) -> B4 through B6/B5. OK.
- gaterun flags `--record`/`--evidence` and target `acceptance-m3-rows` (A3): A7, B1, B2, B5, CC6 -> A3 through A5. OK. Checked on origin/project/12: `recordFile` and `<out>/m22` are fixed as A3 says (`evidence.go:24`, `engine.go:253`, `:457`); `--table` takes a folder (`main.go:91`); the validator needs a non-empty `uc`, allows an empty `proves`, and allows at most one `last` row per step, so the rows of B1, B2, and CC6 need no gaterun change. `gate-tools` builds gaterun (`Makefile:54-58`) and the pin `gateToolCalls` is at `cmd/lba/build_test.go:851-857`, as A4 and A7 say.
- test/gate/internal/axtree (B3): only B3's own code in clientrun and gaterun import it. No other consumer. The five functions exist at `ui.go:183-341`. See finding 3.
- Task files as data surface: t8.json/t9.json (A3) -> A5 direct. t23.json (B1) -> CC4 direct, B5 direct, B3 MISSING (finding 1). hard.json (B2) -> B5 direct. t25.json (B3) -> CC5 direct. retry.json (B4) -> B5 direct, CC6 through B6.
- Page report keys `t`/`dom` (B1): B2 copies from the draft text and says so; B4 not blocked (finding 2); B5 direct.
- `investigate clientsize` (A6): only A6 and A7 (direct). `tools.json` (B3) is a different list from A6's captures, and B3 says so.

Direct edges that are present only through the closure (A7 -> A3/A4/A5; B-series -> A-series; CC6 -> A3/B4) are not reported: the order they give is the same.

Not findings, noted in passing: B4's Out list attributes `fake_calls` to #A4 (line 1936), but A4 puts it out of scope and A5 owns it. A6 handles the M3.md order itself ("If #A7 is not merged yet, this issue makes the file with only that section").
```

### Check 10-cross-board-overlap

```
Verdict: passes but for one overlap that the order of D27 does not resolve (the finding). All other overlaps are with P12 only and are resolved by order (plan section 8, step 4; A0 blocks each issue and checks #276 CLOSED).

LIVE BOARDS (gh project list, 2026-11-25T01:48Z)
- P12 LBA M2.2 (epic #276): LIVE. Heartbeat 2026-11-25T01:05Z (older than 15 min), but Active wave is non-empty: '[265] running; then 266, then the gate loop'. gate: pending, 2 of 76 criteria proven.
- P11 LBA M2.1 (epic #148): not live. Session ended 2026-11-22, Active wave [].
- P10 L3 (epic cleotev/baske#546): not live. Paused 2026-11-22, Active wave []. Its repos are cleotev/baske and cleotev/hellollm, so no M3 path can match.
- P2, P6, P7, P8 (baske, hellollm), P9 (all Done): no browser_agent path in open work. P13 is this project (0 items).

P12 OPEN ISSUES WITH WORK LEFT
The Completed list of #276 holds 241-264, 267-275, 304-306, 309, 312, 321; all are merged on origin/project/12 (tip 059a030, the commit the drafts cite). Work left: #265 (running), #266 (next), then gate-fix issues that do not exist yet.

OVERLAP MATRIX (M3 draft <-> P12 issue — path)
- B6 <-> #265 — test/acceptance/m22/rows/cc9.json (#265 may correct a `step` key; B6 changes the wait and `within_ms` numbers of CC9-expiry and CC9-worker, and names the rows by id). Resolved by order.
- B3, B1 <-> #265 — test/acceptance/m22/rows/ (read only in M3: control names of cc2, cc3, cc6, cc9; #265 adds m22.json). Resolved by order. M3 rows are in test/acceptance/m3/rows/, a separate folder.
- A0 <-> #265 — test/acceptance/M2.2.md (new in #265; not on origin/project/12 yet; A0 check `record-m2.2` reads it). The regex of A0 agrees with the form of `M2.1.md:7`, which #265 copies. Resolved by order, but for the SEED line: see the finding.
- A3 <-> #265 — test/gate/gaterun (#265: 'no change'; A3 adds --record and --evidence). No conflict.
- A7, C2 (A0 and A1 exclude it) <-> #266 — CLAUDE.md. Resolved by order; C2 says 'find each text by its heading'.
- A1, C1, C2 <-> #266 — docs/DEV_SETUP.md. Same. #266 adds sections and renames none of the headings that M3 cites.
- A0, A2, A3, A4, A5, A6, B1, B2, B3, B4, C2, CC6 <-> #266 — test/README.md. #266 adds rows to the tool table and notes, so `:9-41`, `:408`, `:1146-1157`, `:1191` move. Each M3 citation also names its section or table ('Run the tests', 'One row', 'The checks', 'References', 'Not run live yet'); all exist at 059a030. Resolved by order.
- A0, A4, A5, A7, B3 <-> #266 — test/gate/README.md (path table `:5-18`, live target list). Resolved by order; cited by table name.
- A0, A1, A2, B5, B6, C2, C3 <-> #266 — BROWSER_AGENT_SPEC.md. #266 adds 'Gate records' to 17.4 and lines in sections 5, 6, 10, 12.1, 13, 18.1, so each spec line number after about `:109` moves. The 17 anchors of A0 are found by start text; each is unique at 059a030 and at the stated line. The lines of B6 that are not anchors (`:456`, `:1342`, `:1365-1368`, `:1615-1616`, `:450`, `:1172`, `:1076`, `:1174`, `:1716`) each carry a section and item name, and B6 says 'If a line moved, find the text by the name of its part'. Resolved by order. Small text error, no finding: B6 and C2 say '#A0 records the lines on `main`', but the anchor table of A0 does not hold those B6 lines.
- NOTICE, go.mod, extension/package.json (#266 checks only): no M3 draft touches them.

NOT RESOLVABLE NOW (no finding)
The P12 gate loop has not run (G1, G2, G3 pending), so its fix issues can still change files whose lines M3 cites and A0 does not check: test/gate/gaterun (`evidence.go:24`, `engine.go:253`, `:457`, `main.go:91-94` in A3), extension/src/tools/act.ts and input.ts (B6, A0 TBD-2), cc9.json line numbers (B6). The drafts name the function, row id, or constant beside each line, and A0 reads the TBD-2 hops again on `main`, so a worker is not misled. If a gate fix changes one of the six constants, the tool count, the audit keys, or the seed verb, A0 fails and halts as designed.

Proposed cross-board edge (report only): none needed on P12 issues, because M3 starts after #276 closes. The one proposal is in the finding (the SEED line in the M2.2 record or on #265).
```

### Check 11-gate-coverage

```
Result: the check does not pass. 1 blocker, 3 should-fix, 2 defer. Milestone edges and code citations hold.

TRACE (claim -> gate step -> command -> what it invokes)
- CC1 -> G-A -> `make acceptance-m3-a` -> `clientrun grid --test T8`, rows `chains/cc1.json` (A7 condition 2). Also in-issue live runs (CC1). OK, but see finding 2.
- CC2 -> G-A -> same grid, rows `chains/cc2.json`; in-issue wrong-model run. OK.
- CC3 -> G-A -> `clientrun grid --test T9`, rows `chains/cc3.json`, cell `baseline` first. OK, but see finding 2.
- CC4 -> G-B -> `make acceptance-m3-b` -> `clientrun grid --test T23`. NOT OWNED: finding 1. B5 criteria cover only captcha-away = user_step and file/clipboard = missing_action.
- CC5 -> G-B -> `clientrun grid --test T25` -> `t25-verdict.json`. B5 table 'T25' covers 5 conditions; the 10 rows of CC5 are not owned: finding 1.
- CC6 -> ROWS -> `make acceptance-m3-rows` -> `gaterun run --table test/acceptance/m3/rows --step g1 --record M3-rows.md --evidence m3-rows` (rows `values.json`), plus one `clientrun run --cell hermes-qwen --task retry-buy`. OK. Regression of earlier gates missing: finding 3.

UC -> gate
- UC1-UC4, UC10: G-A (T8 grid, CC1/CC2 rows). UC5: A5 in-issue live run (limit 5 s); G-A only by records. UC6, UC7: A5 live runs, G-A records.
- UC8, UC9: no gate step. Only the in-issue live captures of A6 (`clientrun run ... --mode`, `investigate clientsize`), with a halt-and-ask on a dropped tool. A7 leaves the section a place and G-A does not read it. Not raised as a finding: A6 names command, computer, and failure rule.
- UC11: G-A (T9 grid, CC3). UC12-UC15: G-B (T23, HARD). UC16: G-B (RETRY grid, 6 runs) and CC6. UC17-UC20: G-B through `measures.json` (B4 writes it inside `run`/`grid`). UC23: G-B (T25).
- UC21: G-C (`make acceptance-m3-c` -> `clientrun grid --test T8 --real-profile --runs 1`), then C2. UC22: C3, no live run needed.
- `smoke` tags: still TBD-6 (owner the person); C1 carries it as `{{decision:real_profile_tasks}}`.

GATE STEPS (who / computer / time / on failure)
- BASE `make m3-base`: agent of A0 / either Mac / under 2 min / halt and ask, PR not merged. Complete.
- ROWS `make acceptance-m3-rows`: gate subagent / remote Mac with grants / minutes / a failed row stops G-A and G-B (prerequisite of both targets). Complete.
- G-A: gate subagent / remote Mac, idle, unlocked / 4-6 h (A7 says 3-5 h) / void repeated 2 times, `daemon_stayed` stops, one rerun for a harness reason, chain rows halt and ask. Exit-code conflict: finding 2.
- G-B: gate subagent / remote Mac / 10 h or more / three fail rules, DECIDE step halts for the person. No rerun rule of its own: finding 6.
- G-C: the person with the agent of C1 / remote Mac / about 2 h / four fail rules, seven refusals. No rerun or halt rule: finding 6.

MILESTONE EDGES (read from each 'Blocked by')
- M-B first drafts: B1, B2, B3 block on A7; B4 on A7 and B3. A7 closes only with the live G-A criterion. OK.
- B6 on B5; CC6 on B6; C1 on CC6; C2 and C3 on C1. OK. Each draft but A0 blocks on A0. OK.

ACCEPTANCE DRAFTS AND CODE
- A7 and B5 add one make target and form sections, no runner code. C1 adds the flag `--real-profile`, the audit cut, and seven refusals to `clientrun` in the same draft that runs G-C; it is stated openly with three refusal criteria, so not raised.
- No tool builds the T8/T9/T23 tables: finding 5.

CODE CHECKED on origin/project/12 at 059a030 (all hold): `Makefile:6-9` (.PHONY), `:54-58` (gate-tools), `:65-69` (gate-awake, gate-preflight), `:79-81` (gate-run-tools), `:141-142`, `test-fast`; `gaterun run` has `--table`, `--step g1|g2`, `--bin`, `--dry-run` and writes `M2.2.md` and `m22/` (so A3 must add `--record`/`--evidence`, as it says); `test/server/main.go:35` default `127.0.0.1:8765` and the `listening on` line; `internal/paths/paths.go` (release audit file under `~/Library/Application Support/lba`, test root under `LBA_TEST_ROOT/state`); `internal/config/config.go:70` `--client-name`; `GATE_DRY_RUN` read by `scratch`.
```
