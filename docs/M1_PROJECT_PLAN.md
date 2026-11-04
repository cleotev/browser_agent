# M1 project plan: LBA skeleton

Status: draft, not on GitHub. Date: 2026-11-04. Stage: Phase 1, registry frozen and amended once (section 3.5). Research started on 2026-11-04.

PLAN_STAGE: 1

Source: `BROWSER_AGENT_SPEC.md` draft 0.3 (M1 scope only). An earlier task plan was discarded on 2026-11-04. This file now holds its open questions, risks, and checks (section 6).

Board: [P9: LBA M1 skeleton (#9)](https://github.com/users/cleotev/projects/9). The board is empty. Slug: `P9-lba-m1`.

No issue, epic, or comment goes to GitHub until the user says so.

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
| 2026-11-04 | Branch | All M1 work goes on the branch `m1`. The changes of 2026-11-03 and this plan are committed there. `main` does not change until the user says so. | This answers the first open question of the discarded plan. |
| 2026-11-04 | M1 stop | With no Stop control, the user quits the client or closes the group. Quit detaches the debugger through `client_gone`. Closed tabs end the debugger link. | The kill switch stays in M2 (UC-D5). |

The spec does not change yet. These decisions must go into the spec with a date:
1. Section 13: the audit log and the side panel move to M1.
2. Section 7, item 7.1 and item 7.3: the default label and the bind window.
3. Section 3 (R4) and section 17: the `client_gone` message and the host exit rule. Section 17 says that an event comes from the extension, and `client_gone` comes from the host.
4. Section 17, `hello` item 2: `browser_id` in the inner `browser_status` response.

## 3. Use case registry (frozen 2026-11-04)

Tags:
- `in`: in M1 scope.
- `smoke: yes`: safe in the real signed-in profile with test pages.
- `smoke: no`: use a test profile only.

LBA has no dev and prod lanes, so "prod" here means the real Chrome profile of the user.

A test profile is a second profile in the same Chrome user data directory, because R9 forbids `--user-data-dir`. It shares one Chrome process with the real profile. The extension must be loaded in that profile. Set it with `--profile`.

CAUTION: A use case that quits Chrome (UC4, UC5, UC13) closes all profiles. Save your work first.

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
| UC13 | As an MCP client, I lose Chrome during a session, so that the host exits, the daemon removes that browser, an open call ends with `no_browser` and does not hang, the next call returns `no_browser`, and the link comes back when Chrome returns. | `in`, `smoke: yes` |
| UC14 | As an MCP client, the user clicks Cancel on the debugger bar, so that the next result starts with `debugger_detached`. | `in`, `smoke: yes` |
| UC15 | As the user, I close an agent tab or the whole group by hand, so that the extension removes the closed tabs from the agent tab set, `tab_list` shows no dead tab, and the next `tab_open` makes a new group. The `group_lost` event stays in M2. | `in`, `smoke: yes` |
| UC16 | As an MCP client, I navigate to a page that fails, so that each error carries a `fix` with the next step. This covers a `chrome://` page, a policy block, a connection failure, and a top-frame `data:` URL. | `in`, `smoke: yes` |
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
| UC-D7 | Moved the debugger detach to M1. | UC20 needs it. |

## 4. Acceptance gate

M1 is done when T1, T2, T3, and T19 pass and each `in` use case has a recorded pass. Each record has the date, the Chrome version, and the evidence. The results go in `test/acceptance/M1.md`.

| Check | Use cases |
|---|---|
| Spec test | UC1 (T2), UC2 (T1), UC4 (T3), UC5 (T19) |
| MCP probe run | UC3, UC6, UC9, UC10, UC16, UC19, UC21, UC22 |
| MCP probe run and a person action | UC13, UC14, UC15, UC17, UC18, UC20 |
| A person looks | UC7, UC8 |
| Record check | UC11, UC12 |

UC18 and UC19 each need one recorded run in M1. T4 and T25 stay in M2.

The test bed has three parts:
1. A test server with static pages. It logs `Sec-Fetch-User`, `Sec-Fetch-Site`, and `Referer` for each request.
2. Test pages: one writes `navigator.webdriver` and `document.visibilityState` into its text, one has hidden text, and one is long.
3. An MCP probe on stdio. It runs a list of calls and prints each result. Two probes at the same time serve UC19.

## 5. Build order constraints

Each item must be done before the item that follows the arrow.

1. Envelope schema → Go protocol package, extension envelope types.
2. Extension key and manifest → native messaging registration → extension native port.
3. `lba host` → extension native port. The port has nothing to connect to without the host.
4. Daemon core and config → MCP surface → the tools.
5. Extension native port → CDP layer, agent tab set, group, badge, and side panel → the tools.
6. Side panel and extension window → `browser_launch`. The bind prompt needs them.
7. Navigate investigation → `navigate`.
8. `page_text` investigation → `page_text`.
9. Open items 4 and 5 → `browser_launch`. Open item 5 needs only a minimal native port.
10. `navigate` and `page_text` → the "Enable?" column.
11. All tools and the audit log → the acceptance run → the spec records.

The longest chain goes through the extension: schema, extension setup, key and manifest, registration, native port, CDP layer, tools, `navigate`, "Enable?" column, records. This count has no time estimates. Start the extension work early.

## 6. Carried from the discarded task plan

### 6.1 Investigations

Run the commands by hand from the DevTools console of the extension service worker. Record each result in the named spec section with the date, the Chrome version, and the mark "verified".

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

### 6.3 Open questions for Phase 2

| ID | Question | Recommendation |
|---|---|---|
| Q1 | M1 has no site permission check. Is the M1 build for the author and test pages only? | Yes. Show `permissions: none (M1)` in `browser_status`. This field is not in spec 16. |
| Q2 | The spec names config keys but no file. Which file and format? | `~/.config/lba/config` with `key = value` lines and no new module, because spec 7.6.6 writes `launch = false`. |
| Q3 | Accept a local extension ID now and a possible store ID at M5, with both in `allowed_origins`? | Accept. The key that we make now fixes the ID for "load unpacked" only. |
| Q4 | Spec 6.7.4 names `proc_pidpath`, which needs cgo. Read the path with `sysctl` `kern.procargs2` through `golang.org/x/sys/unix`? | Yes, so `lba` stays one static file. Record the change in spec 6.7.4. |
| Q5 | Is the acceptance run the MCP probe plus a person for the visual checks? | Yes. Section 4 uses this method. Full automation of the visual checks waits for M3. |

### 6.4 Risks

1. **SDK argument checks.** The SDK can reject a call against the tool schema before the daemon sees it. Its text may have no fix. Check this before the MCP surface work. Not verified.
2. **Extension ID and the Web Store.** The local ID and the store ID can differ (Q3, spec 14, unverified).
3. **Chrome internals.** `Local State` and the singleton behavior can change with a Chrome update. A parse failure returns `launch_failed` with a fix.
4. **Worker restart.** A worker restart loses memory state. An open port keeps the worker alive (verified), but a host crash closes the port. Keep the agent tab set in `chrome.storage.session`.
5. **A launched Chrome tied to the daemon.** If Chrome inherits the stdio or the process group of the daemon, a client exit can stop Chrome or break the MCP stream. Start Chrome in its own session with no stdio.
6. **No site permissions in M1.** The M1 build can open any site with the sign-ins of the user (Q1).
7. **One debugger bar for each tab.** `navigate` attaches the debugger, so each agent tab shows the bar from M1. This is the design (spec 12.1).

### 6.5 Checks and design notes

Not verified. Confirm each one in the research step:
1. `chrome.debugger.attach` may need host permissions.
2. The macOS peer id comes from `LOCAL_PEERCRED` through `golang.org/x/sys/unix` (from general knowledge). The spec names `getpeereid`.
3. The registration file goes in `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/<name>.json` (from general knowledge).
4. `chrome.storage.session` keeps the agent tab set after a worker restart (from general knowledge).
5. A side panel can be closed after a launch, so the bind prompt can need the extension window (from general knowledge).

Design notes:
1. Chrome starts one host process for each profile that opens a port (verified, spec 12). So a daemon can see more than one host, and that is how it learns about a second browser (R1).
2. The M1 manifest permissions are `debugger`, `nativeMessaging`, `tabs`, `tabGroups`, `sidePanel`, and `storage`. M2 adds `downloads`, `notifications`, `contextMenus`, and the `commands` key.
3. The manifest has no `web_accessible_resources`, `externally_connectable`, or `content_scripts`.
4. The extension builds with `tsc` and no bundler, as ES modules for an MV3 module service worker.
5. Schema checks in Go use `github.com/google/jsonschema-go`, which the SDK brings, so they add no module.
6. `golang.org/x/sys` is a new module. Add it to `NOTICE` (BSD-3-Clause). The SDK has Apache-2.0 and MIT parts (spec 12.4).
7. The daemon fills the host name in `browser_status`, because the extension cannot read it. This is correct for a local link only. Record it for M6.
8. The audit log is `~/Library/Application Support/lba/audit.jsonl` with mode 0600. The password mask waits for `act` in M2.
9. The private extension key stays out of git. `docs/DEV_SETUP.md` records the extension ID.

## 7. Next steps

1. Run the research workflow against this registry.
2. Put the open questions of section 6.3 to the user (Phase 2).
3. Move the dated decisions of section 2 into the spec.
4. Draft the issues in this file for the user to read.
5. Post to GitHub only when the user says so.
