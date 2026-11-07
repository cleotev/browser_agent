# M1 project plan: LBA skeleton

Status: filed on GitHub and approved. Date: 2026-11-04. Stage: complete, registry frozen and amended (section 3.5). Research done on 2026-11-04. Phase 2 decisions are in spec section 17.1.

PLAN_STAGE: done

Source: `BROWSER_AGENT_SPEC.md` draft 0.3 (M1 scope only). An earlier task plan was discarded on 2026-11-04. This file now holds its open questions, risks, and checks (section 6).

Board: [P9: LBA M1 skeleton (#9)](https://github.com/users/cleotev/projects/9). Slug: `P9-lba-m1`. Epic: [#25](https://github.com/cleotev/browser_agent/issues/25). Issues: #1 to #24, and #26. The epic is the canonical copy of the registry and the gate table.

## 1. Umbrella sentence

Build the M1 skeleton of LBA (extension, `lba host`, `lba mcp`, seven tools), so that an MCP client can open a page in the user's real Chrome, read its text, and start Chrome with no automation flag, and tests T1, T2, T3, and T19 pass on macOS arm64.

## 2. Scope decisions

| Date | Item | Decision | Conflict that it settles |
|---|---|---|---|
| 2026-11-04 | Audit log | M1 builds the audit log (UC21). | Spec section 13 puts the audit log in M2. |
| 2026-11-04 | Side panel | M1 builds the panel with status, the call log, and the bind prompt. The Stop button stays in M2. | Spec section 13 lists the side panel in M2. T1 in M1 needs the panel to show the call. UC7 needs the prompt. |
| 2026-11-04 | Bind prompt | The prompt shows in the side panel. If the panel is closed, it opens in a small extension window and the badge shows `?`. `browser_launch` waits for the answer. The 15-second limit applies to `hello` only. | Spec 7.7.3 names only the side panel. Spec section 6, item 1 gives this window rule for permission prompts. |
| 2026-11-04 | Browser label | The daemon sets the label to the profile display name from `Local State`. With no name, it uses the profile directory. | Spec 7.7.1 has the user type the label in the side panel, and UC-D9 defers that. The pairing file still needs a value. |
| 2026-11-04 | Client exit | The host sends `client_gone` to the extension when a daemon socket closes. In M1 the extension detaches the debugger from the tabs of that client. The tabs stay open. | Spec 6.6.6 needs the signal and R4 does not allow it. The "disconnected" label and the rest of the orphan rule stay in M2 (UC-D7). |
| 2026-11-04 | Lost host | The host exits when its stdin closes. The daemon removes the browser of a closed host link. An open call on that link ends with `no_browser`. | `extension_asleep` applies only when the host link stays open and two pings fail. T3 needs `no_browser` after Chrome quits. |
| 2026-11-04 | Late daemon | After `hello` on a host link, the daemon sends a `browser_status` request. The inner response carries `browser_id`. The MCP result does not show it. | Spec 17 names this request, but spec 16 has no `browser_id` in the output. |
| 2026-11-04 | Branch | All M1 work goes on the branch `m1`. Start `/project-orc` with the base-branch override `browser_agent=m1`, so `project/9` is cut from `m1` and the rollup targets `m1`. `main` does not change until the user says so. | This answers the first open question of the discarded plan. |
| 2026-11-04 | M1 stop | With no Stop control, the user quits the client or quits Chrome. Quit detaches the debugger through `client_gone`. Closing the group ends only those tabs, and a running model can open new ones. So to stop, quit the client or quit Chrome. | The kill switch stays in M2 (UC-D5). |
| 2026-11-04 | Gate runs | A gate subagent runs G1, G2, and G3 on a scratch Chrome. A person acts only when macOS needs one. `approval` changes to `auto`, and each row becomes kind `T` or `E`. Merges to `m1` and `main` stay with the person. | The person said: "use a subagent for as much as possible- only needing a person when physically necessary." A spike showed that no step needs a person's hands (spec 17.1). |

These decisions are in the spec since 2026-11-04. Spec section 17.1 is the M1 contract. It also holds the Phase 2 decisions from the research: the host name `lba.host`, host mode detection, the browser choice rule, the bind rules, `bind_declined`, `navigate_failed`, the MCP result form, the page block, the loop breaker reset, the audit keys, and the tab and group rules.

The person gave the word on 2026-11-04: use the recommendations, post to GitHub, skip the chat render, and treat the plan as approved with no sign-off page. Phase 4 has no mockups for the same reason. The UI issue carries spec tables.

## 3. Use case registry (frozen 2026-11-04)

Tags:
- `in`: in M1 scope.
- `smoke: yes`: safe in the real signed-in profile with test pages.
- `smoke: no`: not safe in the real profile, because it quits Chrome or starts it. The gate runs it on the scratch Chrome.

LBA has no dev and prod lanes, so "prod" here means the real Chrome profile of the user.

The gate runs every row on a scratch Chrome, with its own home folder, beside the real Chrome (spec 17.1, "Gate runs"). A quit stops only the scratch pid, so the real profiles stay open. The scratch home has its own profiles, so R9 stays true.

### 3.1 From the spec tests

| ID | Use case | Tags |
|---|---|---|
| UC1 | As an MCP client, I call `browser_status`, so that name, OS, host, profile, and versions match the computer (T2). | `in`, `smoke: yes` |
| UC2 | As an MCP client, I call `tab_open` and `navigate` on `example.com`, so that the tab shows in the agent group, the badge shows ON, and the side panel shows the call (T1). | `in`, `smoke: yes` |
| UC3 | As an MCP client, I call `page_text`, so that I get the main text in a `page` block with `untrusted: true`, with a size cap and a cursor, and with no hidden input text. | `in`, `smoke: yes` |
| UC4 | As an MCP client with Chrome closed, I call `navigate`, so that I get `no_browser`, the `fix` names `browser_launch`, and Chrome does not start (T3). | `in`, `smoke: yes` |
| UC5 | As an MCP client with Chrome closed, I call `browser_launch`, so that Chrome starts with only `--profile-directory`, `hello` arrives in 15 seconds, and `navigator.webdriver` is false. A second call returns `started: false` (T19). | `in`, `smoke: no` |

### 3.2 Implied by the spec, not named in a test

| ID | Use case | Tags |
|---|---|---|
| UC6 | As an MCP client with Chrome open, I call `browser_launch`, so that the non-zero exit of the singleton hand-off is not a failure, for an open profile and for a closed profile. | `in`, `smoke: no` |
| UC7 | As the user, on the first launch of a profile I confirm the bind once, in the side panel or in the extension window if the panel is closed, so that one `browser_id` maps to one profile directory in a 0600 pairing file. | `in`, `smoke: no` |
| UC8 | As the user, I read the group label, the badge, and the side panel, so that I see the client name and its executable path. I can close the panel and calls still run. | `in`, `smoke: yes` |
| UC9 | As an MCP client, I call `tab_list` and `tab_close`, so that I see and close only my own agent tabs. Any other `tab_id` returns `unknown_tab` and names no other tab. | `in`, `smoke: yes` |
| UC10 | As an MCP client with a small model, I send a bad call, so that I get `bad_args` with the exact fix before any envelope leaves the daemon. The fourth identical failed call returns `repeated_failure`. | `in`, `smoke: yes` |
| UC11 | As the author, I record each M1 investigation in the spec, so that M2 starts with a dated fact for each item: the debugger bar, open items 4 and 5, the navigate method, the `page_text` method, focus emulation, the "Enable?" column, and the tool-list size. | `in`, `smoke: no` for open items 4 and 5, `smoke: yes` for the others |
| UC12 | As the author on a new clone, I build, load the extension unpacked, and run one registration command, so that the extension ID stays fixed after a folder move. | `in`, `smoke: yes` |

### 3.3 Edge cases and failure paths

| ID | Use case | Tags |
|---|---|---|
| UC13 | As an MCP client, I lose Chrome during a session, so that the host exits, the daemon removes that browser, an open call ends with `no_browser` and does not hang, the next call returns `no_browser`, and the link comes back when Chrome returns. A link that stays open and fails two pings returns `extension_asleep`. | `in`, `smoke: yes` |
| UC14 | As an MCP client, the user clicks Cancel on the debugger bar, so that the next result starts with `debugger_detached`. | `in`, `smoke: yes` |
| UC15 | As the user, I close an agent tab or the whole group by hand, so that the extension removes the closed tabs from the agent tab set, `tab_list` shows no dead tab, and the next `tab_open` makes a new group. The `group_lost` event stays in M2. | `in`, `smoke: yes` |
| UC16 | As an MCP client, I navigate to a page that fails, so that each error carries a `fix` with the next step. This covers a `chrome://` page, a policy block (mapped by a unit test, because a policy applies to the whole Chrome install), a connection failure (`navigate_failed`), and a top-frame `data:` URL (`bad_args`). | `in`, `smoke: yes` |
| UC17 | As the author, I rebuild only one side, so that the old side returns `protocol_mismatch` with both versions. | `in`, `smoke: yes` |
| UC18 | As an MCP client, two Chrome profiles are connected and I make no choice, so that I get `ambiguous_browser` and no silent pick. M1 builds the code. T4 stays in M2. | `in`, `smoke: no` |
| UC19 | As two MCP clients at the same time, we each call `tab_open`, so that each client gets its own socket, group, and label. M1 builds the routing. T25 stays in M2. | `in`, `smoke: yes` |
| UC20 | As an MCP client that exits, normally or in a crash, I leave no control behind, so that the socket file goes away, the debugger detaches from my tabs, the badge updates, the tabs stay open, and a launched Chrome stays open. | `in`, `smoke: yes` |
| UC21 | As the author, I read the audit log, so that each call has a `start` line and an `end` line with the CDP commands it sent. | `in`, `smoke: yes` |
| UC22 | As an MCP client that starts after Chrome, I call `browser_status`, so that I get the open browser and not `no_browser`, with no `hello` event for this daemon. | `in`, `smoke: yes` |

### 3.4 Deferred (M2 or later)

Each item goes in the "Out of scope" list of the epic.

| ID | Item |
|---|---|
| UC-D1 | `read_page`, `find`, `act`, `screenshot`, `wait_for`, `hand_over`, `tab_add`. |
| UC-D2 | Site permissions, prompts, progress notifications, and the repeat join. |
| UC-D3 | Protected actions, block lists, R-form, and R-url. |
| UC-D4 | The secrets file and `type_secret`. |
| UC-D5 | The kill switch and the Stop button. |
| UC-D6 | The CAPTCHA check and the injection detector. |
| UC-D7 | The orphan group label, the rest of the orphan rule, `group_lost`, and `download_pending`. The debugger detach at client exit is in M1 (UC20). |
| UC-D8 | The `link_click` path of `navigate`. |
| UC-D9 | The manual profile pick and the browser label in the side panel (spec 7.7.1, 7.7.4). M1 uses the `--profile` flag and the first-launch bind. |

### 3.5 Amendments to the frozen registry

Date of all amendments: 2026-11-04. Source: the comparison of the two M1 plans.

| ID | Change | Reason |
|---|---|---|
| UC7 | Added the extension window. | The panel can be closed after a launch. |
| UC11 | Split the smoke tag. | Open items 4 and 5 run the same launch commands as UC5 and UC6. |
| UC13 | Named the host exit and the browser removal. | T3 depends on them. |
| UC15 | Named the removal from the agent tab set. | No earlier work item had it. |
| UC20 | Added the debugger detach, the badge, and the crash case. | The debugger stayed attached after a client exit. |
| UC22 | New. | A daemon that starts after Chrome gets no `hello`. This is the normal start order. |
| UC13 | Added `extension_asleep`. | No use case covered the keep-alive. |
| UC16 | Named the error codes and the unit test for the policy case. | The research found no code for two cases. |
| UC-D7 | Moved the debugger detach to M1. | UC20 needs it. |

## 4. Acceptance gate

M1 is done when T1, T2, T3, and T19 pass and each `in` use case has a recorded pass. Each record has the date, the Chrome version, and the evidence. The results go in `test/acceptance/M1.md`.

| Check | Use cases |
|---|---|
| Spec test | UC1 (T2), UC2 (T1), UC4 (T3), UC5 (T19) |
| MCP probe run in G1 | UC3, UC6, UC9, UC16, UC19, UC21, UC22 |
| Scripted test only, because no Chrome is involved | UC10 |
| MCP probe run with `uidrive` in G1 or G3 | UC7, UC13, UC14, UC15, UC17, UC18, UC20 |
| Window images, judged by a second subagent | UC2 (T1), UC8 |
| Record check | UC11, UC12 |

UC18 and UC19 each need one recorded run in M1. T4 and T25 stay in M2.

Gate steps. Each one runs after all M1 pull requests merge to `project/9`. A gate subagent runs them, one at a time, on a scratch Chrome. The commands use no model. The subagent uses normal agent usage. The times are estimates.

| Step | Who | Time | Command |
|---|---|---|---|
| G1 | Gate subagent, with a second subagent for the images | 15 minutes | `make acceptance-chrome` |
| G2 | Gate subagent | 15 minutes | `make investigate` |
| G3 | Gate subagent | 10 minutes | `make acceptance-lifecycle` |

A person acts in one case only: `make gate-preflight` reports a missing macOS grant or a locked screen. Both grants exist for this terminal on 2026-11-04. Merges to `m1` and `main` stay with the person. These are decisions, and no gate step depends on them.

The test bed has three parts:
1. A test server with static pages. It logs `Sec-Fetch-User`, `Sec-Fetch-Site`, and `Referer` for each request.
2. Test pages: one writes `navigator.webdriver` and `document.visibilityState` into its text, one has hidden text, and one is long.
3. An MCP probe on stdio. It runs a list of calls and prints each result. Two probes at the same time serve UC19.

## 5. Build order

GitHub issues and their `## Blocked by` sections hold the order. The epic is #25. The waves are:

1. Contract.
2. Go base.
3. Paths and pairing store, extension base, test bed.
4. Registration, host, config, gate harness.
5. Daemon core, native port.
6. MCP surface, CDP layer.
7. Audit log, tab set and badge.
8. Panel and window, the four tab tools.
9. `navigate`, `page_text`, `browser_launch`.
10. Investigation kit and the three chain issues.
11. Developer setup and records.

Investigations no longer block code. `navigate` and `page_text` use the defaults of spec 17.1, each in one function. `browser_launch` treats any exit of the hand-off as normal. Gate step G2 checks these defaults. If G2 chooses another method, the gate files a defect. Investigation records go into the spec when G2 runs.

## 6. Carried from the discarded task plan

### 6.1 Investigations

The gate subagent runs these items on the scratch Chrome (G2). Console items run through CDP in the setup run. The orchestrator records each result in the named spec section with the date, the Chrome version, and the mark "verified".

| Item | Method | Records in |
|---|---|---|
| Debugger bar | Record the bar text, its position, the effect on `innerHeight`, and the `canceled_by_user` detach after a click on Cancel. | 12.1 |
| Open item 4, second Chrome process | Run the launch command with Chrome open, for an open profile and for a closed profile. Record the output and the exit code. | 7.6.1, 12 |
| Open item 5, wake at Chrome start | Quit Chrome, run the launch command, and look for the host process and `hello`. If no port opens, test a first window or tab as the wake. | 7.6.3, 12 |
| Navigate method | Compare a typed URL, `Page.navigate` with `transitionType: "typed"`, and `chrome.tabs.update({url})`. Apply the rule in spec 18, item 9.3. | 18 item 9.3, 12.5 |
| `page_text` method | Compare `Accessibility.getFullAXTree` and `DOMSnapshot.captureSnapshot` on the test pages and three real pages: text quality, size, hidden-text leaks, and time. Record whether `DOMSnapshot.enable` is necessary. | 18.1 |
| Focus emulation | On a background tab, read `document.visibilityState`, `document.hasFocus()`, and the frame rate before and after the command. This is an input to the hidden-tab decision of M2. | 12.5 |
| "Enable?" column | Read the command log for each M1 tool. | 18.1 |
| Tool-list size | Record the bytes of `tools/list` and the count method. Project the full P0 list from draft schemas. If the projection is over 3,000 tokens, report it before M2. | 5, 8 |

### 6.2 Open decisions of spec 12.6

| Item | Milestone | Reason |
|---|---|---|
| 1. The renamed button | M2 | It is a protected-action rule, and M1 has no click. |
| 2. Password field detection | M2 | M1 has no `type` and no `read_page`. |
| 3. The result of `act` | M2 | M1 has no `act`. The tool-list size gives data for the choice. |
| 4. `bad_args` before the backend | M1 | UC10 applies the rule to the M1 tools. |
| 5. The navigate path after a declined click | M2 | It needs a declined click. Keep one check function on the navigate path for M2. |
| 6. The download event | M2 | M1 has no click and no `downloads` permission. |
| 7. Chrome dialogs | Split | UC16 records the `data:` URL refusal. The "Save password?" dialog is M2. |
| 8. The rule file must not be readable by the model's other tools | M2 | The block lists are M2. M1 makes `~/.config/lba/` with mode 0700. |
| 9. The repeat join with a real client | M2 | It needs permission prompts. |

### 6.3 Answers for Phase 2 (2026-11-04)

| ID | Question | Answer |
|---|---|---|
| Q1 | M1 has no site permission check. Is the M1 build for the author and test pages only? | Yes. `browser_status` shows `permissions: none (M1)`. |
| Q2 | Which config file and format? | `~/.config/lba/config`, in the line form of spec 17.1. |
| Q3 | Accept a local extension ID now and a possible store ID at M5? | Accept. |
| Q4 | How to read the parent path with no cgo? | `proc_info` by syscall, with `kern.procargs2` as the fallback. The research changed the first recommendation, because `kern.procargs2` can be rewritten by the process. The syscall number has no Apple stability promise. |
| Q5 | Is the acceptance run the MCP probe plus a person? | First answer: yes. Replaced on 2026-11-04: a gate subagent runs it, with the MCP probe and `uidrive`. |

### 6.4 Risks

1. **SDK argument checks.** Closed on 2026-11-04. The generic `mcp.AddTool` checks first and its text has no fix. M1 uses raw `Server.AddTool` (probe on real stdio).
2. **Extension ID and the Web Store.** The local ID and the store ID can differ (Q3, spec 14, unverified).
3. **Chrome internals.** `Local State` and the singleton behavior can change with a Chrome update. A parse failure returns `launch_failed` with a fix.
4. **Worker restart.** A worker restart loses memory state. An open port keeps the worker alive (verified), but a host crash closes the port. Keep the agent tab set in `chrome.storage.session`.
5. **A launched Chrome tied to the daemon.** If Chrome inherits the stdio or the process group of the daemon, a client exit can stop Chrome or break the MCP stream. Start Chrome in its own session with no stdio.
6. **No site permissions in M1.** The M1 build can open any site with the sign-ins of the user (Q1).
7. **One debugger bar for the extension.** The bar shows on all tabs while any tab is attached, and Cancel stops all clients (from the Chromium source, 2026-11-04). This is a known limit of the design.
8. **A slow bind answer.** Hermes stops at 300 seconds and sends no progress token (code read). The late confirm rule keeps the answer, and a repeat call joins the prompt.
9. **`proc_info` by number.** The fallback covers a change in a later macOS.

### 6.5 Checks and design notes

Settled by the research on 2026-11-04:
1. `chrome.debugger.attach` needs no host permissions (Chromium source).
2. The macOS peer id comes from `LOCAL_PEERCRED` through `unix.GetsockoptXucred` (run on this computer).
3. The registration folder is correct (Chrome docs).
4. `chrome.storage.session` survives a worker restart (Chromium source).
5. `chrome.sidePanel.open` needs a user gesture, so the extension window is the normal path after a launch (Chromium source).

Live checks that stay open are in the investigation kit issue. They run in gate step G2.

Design notes:
1. Chrome starts one host process for each port. A profile with the extension opens one port, so a daemon can see more than one host (R1). G2 checks this.
2. The M1 manifest permissions are `debugger`, `nativeMessaging`, `tabs`, `tabGroups`, `sidePanel`, `storage`, and `alarms`. The manifest also has `action` and `side_panel.default_path`. M2 adds `downloads`, `notifications`, `contextMenus`, and the `commands` key.
3. The manifest has no `web_accessible_resources`, `externally_connectable`, or `content_scripts`.
4. The extension builds with `tsc` and no bundler, as ES modules for an MV3 module service worker.
5. Schema checks in Go use `github.com/google/jsonschema-go`, which the SDK brings.
6. `NOTICE` lists the nine linked modules. `golang.org/x/sys` is already linked through the SDK.
7. The daemon fills the host name in `browser_status`. This is correct for a local link only. Record it for M6.
8. The audit log is `~/Library/Application Support/lba/audit.jsonl` with mode 0600. The password mask waits for `act` in M2. The URL and argument mask is in spec section 6, item 8 (2026-11-06).
9. The private extension key stays out of git. `docs/DEV_SETUP.md` records the extension ID.
10. M1 is purely additive. It moves no caller off anything. The stand-in stays.

### 6.6 Second-pass review (2026-11-04)

The review ran all eleven checks. 104 findings survived refutation, with many duplicates. Fixes are in spec 17.1 and in the issues. The Decline rule was a choice for the person, and the plan used the first option: a bind is only a name map. Off-screen text stays in `page_text`, as for a screen reader. Seven small gaps are in the Out of scope list of the epic.

### 6.7 Gate correction (2026-11-04)

The person asked why the gates ran by hand. The first answer had no test behind it, so a spike tested each limit. The real Chrome stayed open, and the spike did not touch it. Spec 17.1 has the results. The correction added #26 and changed #3, #6, #19, #20, #21, #22, #23, and the epic. Checks 6, 7, and 11 ran again by script and by reading, with no new workflow.

## 7. Next steps

1. Start `/project-orc 9` when the person says so, with the base-branch override `browser_agent=m1`.
