# M5 project plan: LBA, packaging for others

Status: Approved (2026-12-02). Filed on GitHub (section 13): the epic #516 and the issues #479 to #515 on the board P15. The person approved the sign-off page v1 (https://claude.ai/artifact/Q668tjgfsp8A5i6EnGs1TF) with the merge policy `auto` and the recommendations of its questions Q1 to Q5, and the approval comment is on #516. M4 is not done, so the board starts only after gate step START.

Amended on 2026-12-06: the person waived the store submittal (ruling P9) and approved the amendments AM65 to AM76 of section 14. The sign-off page v1 does not cover the amended plan. The person approved the sign-off page v2 (https://claude.ai/artifact/5Sg7Q8yPiefDHfSCaXd4i1) on 2026-12-07, with the merge policy `auto` and the recommendations of its questions Q1 to Q5 (the rulings W1 to W10 of section 14.6 stay as they are), and the second approval comment is on #516. PR #584 merged `m4` into `main` on 2026-12-07, so gate step START can run, and the board starts after it.

PLAN_STAGE: done (the correction of 2026-12-06, section 14, is filed, checked, and approved with the sign-off page v2 on 2026-12-07; the next steps are gate step START and then `/project-orc 15 --merge-rollup` with the base `m5`)

Board: [P15: LBA M5 packaging (#15)](https://github.com/users/cleotev/projects/15), made on 2026-11-30. Slug: `P15-lba-m5`.

Source: `BROWSER_AGENT_SPEC.md` draft 0.3, section 13, item 5, and section 14 (items 1 to 11, and the open questions 2 and 3). Also the M5 items that other sections defer: section 6, items 2.4, 3, 12.6, and 12.8, section 12.5, and the debugger bar text of section 17. The M4 plan, section 2.7, defers two items to M5. `main` is at a672bd5.

State at the start: M3 (board P13) is in progress. M4 (board P14) is filed and approved, and all its 29 items are Todo. The repository is private, with no tag, no release, and no CI.

Test levels: spec section 10.1 applies to all M5 work.

## 1. Umbrella sentence (approved 2026-11-30)

Package LBA for people other than the author: a published `lba` program and extension, one command to install and one to remove, a quick start for each client, a fault guide, a threat model with the known limits, and a privacy statement, so that a stranger on a clean macOS arm64 account with Google Chrome installs LBA, connects an MCP client, and completes the T8 task with no help from the author and no install step that the documents do not give.

## 2. Use case registry (frozen 2026-11-30)

Tags:
- `in`: in M5 scope.
- `TBD-n`: the scope depends on M3 or M4 output (section 4).
- `smoke`: safe to run on the real Chrome profile of the user.
- `new`: added after the research. `changed`: the text changed after the research. Section 5 gives the finding.

### 2.1 Install and first run

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC1 | As a stranger, I install `lba` with one command, and the same command writes the native messaging file, so that I do not edit a JSON file by hand. | 14.1 | `in` |
| UC2 | As a stranger, I install the extension from the Chrome Web Store, and the native messaging file accepts its ID, so that the extension connects with no step by hand. The ID itself is decision D5. | 14.2, 14.4 | `in`, `changed` |
| UC3 | As a stranger, I add LBA to Claude Code, to Hermes, or to another MCP client from the quick start, so that my client lists the LBA tools. | 14.7 | `in`, `smoke`, `TBD-3` |
| UC4 | As a stranger, the first call with a missing part (no extension, no native messaging file, no Chrome, or no macOS grant for the read of the Chrome profile list) returns an error whose `fix` names the missing steps in words, and the side panel shows the reason and a link to the fault guide, so that I can complete the install alone. | 14.7 | `in`, `smoke`, `changed` (AM63) |
| UC5 | As a stranger on an Intel Mac, on Linux, on a macOS that is too old, or with no Google Chrome, the install stops with a clear message, so that I do not install a program that cannot work. | 14.9 | `in` |
| UC23 | As a stranger, `lba doctor` checks each part of the install (the program version, the native messaging file and its path, Google Chrome and its version, the read of the Chrome profile list, the extension in each profile, the folders and their modes, the length of the socket path) and prints the fix for each fault, so that I find a fault with one command. | 14.7 | `in`, `smoke`, `new`, `changed` (AM63) |

### 2.2 Versions and upgrades

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC6 | As a stranger, when the store updates the extension and my `lba` is older (or the opposite), the error names both release versions, the older side, and the upgrade step, so that I can fix the skew. | 14.8 | `in` |
| UC7 | As a stranger, I upgrade `lba` with one command while Chrome and my client run, and the documents say what I must start again, so that the next session uses the new program. | 14.1 | `in` |
| UC8 | As the author, a release has one version number for the program and the extension, a `lba version` command with a build id, a tag, a changelog, and a build from a clean checkout that gives the same bytes two times and has no test hook, so that each report names one build. | 14.8, #25 | `in`, `changed` |
| UC26 | As a stranger, an update of the extension from the store does not end a Stop, a mask, or a session answer in the middle of my session without a sign, so that an update does not weaken a protection that I set. The mechanism waits for the investigation (D14). | 17.4 | `in`, `new` |

### 2.3 Remove

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC9 | As a stranger, one command removes the native messaging file, the socket folder, and the pairing files, and it asks before it removes the audit log and the recordings, so that no part of LBA stays that I did not keep. | 14.10 | `in`, `changed` |
| UC10 | As a stranger, the uninstall guide also tells me how to remove the extension and its stored answers, the program file, the config folder, the secrets file, the organization policy file, and the entry in my MCP client, so that I can remove each trace. | 14.7, 14.10 | `in`, `changed` |

### 2.4 Documents

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC11 | As a stranger, a fault guide covers "extension not connected", "no debugger bar", "a refused site", `protocol_mismatch`, `ambiguous_browser`, the held debugger bar behind "Continue where you left off", a home folder path that is too long, and a state folder with a wrong mode, so that I fix the common faults alone. | 14.7, 12.5, 17 | `in`, `changed` |
| UC12 | As a stranger, a privacy statement says what LBA stores on the computer, that LBA sends no telemetry and opens no network connection of its own, and that page content goes to my MCP client and to its model. Tests prove the "no connection of its own" part for the program and the extension. | 14.6 | `in`, `changed` |
| UC13 | As a stranger, a limits page states the residual risk (23.6% and 11.2%), the misses of the protected-action patterns, the detector rates, the first category list, the financial category mode as the second layer, the reach of a client with a shell tool, that the audit log covers LBA calls only, that a saved site answer serves each client, the Chrome bubbles that LBA cannot see, the one-bar-at-a-time rule, and what an extension update or a Chrome restart ends, so that I know what LBA does not protect. | 6.2.4, 6.3, 6.12.8, 12.5, 17, 17.4 | `in`, `changed` |
| UC14 | As a stranger, a support list names the Chrome and macOS versions that the release was tested on, the minimum versions, and the Go version for a build, so that I know before the install if my computer works. | 14.9 | `in` |
| UC15 | As a stranger, a reference gives each tool, each config key, and each error code of the shipped build, so that I do not read the spec. | 14.7 | `in`, `TBD-1` |
| UC24 | As a stranger, a user guide explains the site permissions and the prompts, the policy file, the secrets file with its modes, the handover, and Stop and Resume, so that I can use each safety feature without the developer setup file. | 14.7, M2.1 review | `in`, `new` |

### 2.5 Security review and store

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC16 | As the author, a threat model for a hostile web page, a hostile local program, and a hostile MCP client, with a review of the socket rules, of the host link, and of the defense against hostile page text, is done before the release, and each finding is fixed or recorded as a limit. It also settles the three places where the spec disagrees with itself (research TMS-31). | 14.5 | `in`, `TBD-1` |
| UC17 | As the author, the store item has a privacy policy, a single purpose, a written reason for each permission (`debugger` included), the data-use answers, the test instructions for the reviewer with the `lba` install step, an icon, and a screenshot, so that the store review has what it asks for. | 14.4 | `in`, `TBD-1` |
| UC18 | As the author, each shipped artifact (the release archive and the store package) holds `LICENSE` and `NOTICE`, and the notice tests also cover the Go version, the key tables, and the license text of each entry, so that the release meets each license. The test for a missing dependency entry exists already. | 14.11 | `in`, `changed` |

### 2.6 Items that other milestones defer to M5

| ID | Use case | Spec | Tags |
|---|---|---|---|
| UC19 | As a stranger with the store extension, `file_upload` works after one setting that the error text names, so that the store extension does not break T14. | M4 plan 2.7 | `in`, `TBD-2`, `changed` |
| UC20 | As an organization, the policy file can ban a tool by its name, so that an admin can turn off `eval_js` or `file_upload` on a cooperative install. | M4 plan 2.7 | `in`, `TBD-2` |
| UC21 | As an organization, a managed preference (configuration profile) can set the organization policy. | 6.3 | `deferred` |

### 2.7 The stranger test and housekeeping

| ID | Use case | Tags |
|---|---|---|
| UC22 | As the author, a clean macOS guest installs LBA from the public channel with only the documents, by real clicks and typed commands, and runs T8 through one client, so that "a stranger can install and use LBA" has a record. | `in`, `TBD-3` |
| UC25 | As the author, the public suffix list snapshot is new (ruling R18), and the spec, `CLAUDE.md`, `docs/DEV_SETUP.md`, and `SPEC_SUMMARY.html` say what M5 built, so that the next milestone starts from true text. | `in`, `new` |
| UC27 | As a stranger, the audit log does not grow without a limit, so that LBA does not fill my disk or keep each URL for all time. | `in`, `new` |

### 2.8 Deferred

| Item | To |
|---|---|
| A signed and notarized download. The spec decision of 2026-11-03: not before real users ask. | Later |
| A Homebrew tap (D2). | Later |
| CI on pull requests and a release workflow (D12). | Later |
| A window of two protocol versions, so that an extension update does not stop an older `lba` (D11). | Later |
| Intel Mac, Linux, Windows, and other Chromium browsers. | Later |
| The relay, the account link, and the secure secret store. | M6 |
| UC21, the managed preference. | Later |
| A log file of the host and of the daemon (research SWP-12; review F17). For panel state H3 a stranger has only the output of `lba doctor`. | Later |
| A format version for stored state (`pairing.json`, the keys of `chrome.storage.local`). Spec 17.6 says that a file with no version field is format 1, so a later release can add the field (F17). | Later |
| A signed tag, a provenance record, and an SBOM (F17). | Later |
| A sign for the person that a newer `lba` with the same protocol exists (F17). The README says how to learn of one (AM54). | Later |
| Contributor documents and a code of conduct for the public repository (F17). | Later |
| Chrome Beta, Chrome Canary, and Chromium (F17). | Later |
| A gate run for each new Chrome version (F44). The support list says that a newer version is not tested. | Later |
| A path for the store reviewer with an MCP test client and no model (F42, AM41). | Later |
| Three notes of the state matrix (F46): a store item that the store removes after the publish (the fallback is the zip route); a corrupt `pairing.json`, which no check of `lba doctor` reads; and the output of `lba uninstall --force`, which names no client restart. | Later |

## 3. Gate 1 (2026-11-30)

The person read the draft registry and five questions with their recommendations, and wrote "plan it". The planner reads this as: continue with the registry as drafted. It is not a full authority, and it is not the word to post. Section 6 puts each choice to the person as a decision.

## 4. TBDs

| ID | What | Owner | Close condition |
|---|---|---|---|
| TBD-1 | The tool list, the config keys, the error codes, and the permission list of the shipped build. M4 adds eight tools and `protocol_version` 4. | The M5 intake issue | #425 (the M4 epic) closes. **Closed on 2026-12-07.** #425 is closed, and the person approved the proposed close of #483 (section 4.7). Section 4.2 has the lists. |
| TBD-2 | The M4 behavior of `file_upload` and of the policy file that UC19 and UC20 extend. | The M5 intake issue | #404 and #425 close. **Closed on 2026-12-07.** Both are closed, and the person approved the proposed close of #483 (section 4.7). Rows 1 and 2 of section 4.3 have the checks. |
| TBD-3 | The M3 findings that M5 must fix or document, the verified client entries of Claude Code and Hermes (#369), and the T8 tools (`t8.json`, the pages, `clientrun`). | The M5 intake issue | **Closed on 2026-12-02.** #370 and #369 are closed, and PR #478 merged `m3` into `main` (1306f02). Section 4.1 has the facts. Confirmed on the merged tree by #483, and the person approved the confirmation on 2026-12-07 (section 4.7). |

Proposed close (#483, 2026-12-07): TBD-1. #425 is closed, and `m4` is in `main` (196e9d0). Section 4.2 has the four lists of the shipped build, each from the code with its command: 22 tools, 7 config keys, 37 error codes with the 2 codes of #480, and 14 permissions. #508 writes the reference and its test from parts 1 to 3, and #509 uses part 4. Approved by the person on 2026-12-07 (Q1, section 4.7), so TBD-1 is closed.

Proposed close (#483, 2026-12-07): TBD-2. #404 and #425 are closed. Rows 1 and 2 of section 4.3 have the two checks. M4 gave the "Not allowed" answer of Chrome no code of its own, added no section to `policy.md`, and did not move the policy read. So #496 and #491 work as their drafts say, but for one check of the row `A17-off` of #496 (row 1, question Q2). Approved by the person on 2026-12-07 (Q1 and Q2, section 4.7), so TBD-2 is closed.

Proposed close (#483, 2026-12-07): TBD-3. It is closed since 2026-12-02, and this line confirms it on the merged tree: each fact of section 4.1 holds on `main` at 196e9d0, with the notes of section 4.3. Section 4.3 has one proposal for each M3 output, section 4.4 has the client entries, and section 4.5 has the T8 tools. The intake proposes no new M5 issue. It proposes changes of the drafts of seven issues (#496, #505, #506, #507, #508, #511, and #515; questions Q2 to Q10 of section 4.6). The person approved the confirmation and each change on 2026-12-07 (section 4.7).

### 4.1 Facts from M3 (2026-12-02)

The check of 2026-12-02: PR #478 merged `m3` into `main` at 1306f02, and the M3 epic #371, #369, and #370 are closed. M4 has not started: the epic #425 is open, its 28 issues are in Todo, no branch `project/14` exists, and `m4` has only the three plan commits on a672bd5. So TBD-1 and TBD-2 stay open, and gate step START waits for M4.

1. **The T8 tools are on `main`.** Each M3 path that the drafts cite exists there: `test/acceptance/m3/tasks/t8.json`, `test/acceptance/m3/rows/`, `test/acceptance/m3/cells.json`, `test/acceptance/m3/clients/claude/client.json` and `mcp.json`, `test/pages/m3/t8/`, and `test/gate/clientrun/`. The make targets `acceptance-m3-rows`, `acceptance-m3-a`, `acceptance-m3-b`, `acceptance-m3-c`, and `m3-base` exist, so gate step G3 can name `make acceptance-m3-rows`.
2. **The client entries are verified** (#369, `docs/DEV_SETUP.md`). Claude Code 2.1.333: `claude mcp add` gave a connected entry, and the headless form is `claude -p "<prompt>" --mcp-config <file> --strict-mcp-config --allowedTools "mcp__lba__*"`, with `< /dev/null` when no pipe gives stdin. With no `--allowedTools`, Claude Code denies each LBA call. Hermes `ae2a81c`: `mcp_servers` with `args: ["mcp", "--client-name", "hermes"]`, `hermes mcp test lba`, and `hermes chat -Q -q "<prompt>" -t lba`. #B1 copies these forms, and #A4 confirms them on the M4 build.
3. **The pass bars.** T8 through Claude Code with a hosted model passed 10 of 10 (G-A) and 5 of 5 in the real profile (G-C). The bar of AM26 for S1 and S2 (9 of 10) agrees with the bar of the spec.
4. **Client limits for the documents** (`test/acceptance/M3.md`, "Client limits"). Hermes answers each call itself for about 60 seconds after 3 error results in a row from one server, and with its default mode some models send `args` in place of `arguments`, which Hermes drops with no word. #B3 (`LIMITS.md`) and #B1 (the Hermes entry) state both as limits of the client.
5. **One M3 defect is for M5: #465.** macOS refused the read of `~/Library/Application Support/Google/Chrome/Local State` by the daemon ("Operation not permitted"), because the terminal app that started the client had no Full Disk Access. `profileList` (`internal/daemon/hello.go:111-116`) turns each read error into an empty list, so the panel says only "LBA could not read the profile list." (`extension/src/browser_view.ts:25`), and the pick fails (`internal/daemon/pick.go:59-63`). With no pick, the browser is not paired. `browser_launch` with no record gives `launch_failed` with the fix "Set `profile` by hand." (`internal/daemon/tool_launch.go:160-163`, `:468-471`). A scratch Chrome keeps its data in a test folder, so no earlier gate saw it. Full Disk Access for the terminal app fixed it. No record shows if macOS also refuses the write of the registration file in `NativeMessagingHosts`, because G-C did not run `lba register` (`test/acceptance/M3.md`, "Real profile", step 2). Decision D29 has the ruling.
6. **The public tree** (AM37, AM62). The M3 files on `main` add the home path of the author to `test/README.md`, `test/acceptance/M3.md`, `test/acceptance/m3/base.md`, `test/acceptance/m3/spikes.md`, and `test/acceptance/m3/clients/hermes/client.json`, and the host name `cleos-mac-mini.lan` to `test/acceptance/M3.md`. `TestPublicTree` of #A5 fails on a public file with the home path, so #A5 must replace the home path with `~` in these files, or `release/private.txt` must name them. #A5 decides by the rule of AM62: a gate record stays public, and its home path becomes `~`.
7. **M4.** The base check of M4 (#397) merges `main` into `m4` inside an issue, after `project-orc` cut `project/14`. So before `/project-orc 14`, the person merges `origin/main` into `m4` and pushes (AM39, last sentence).

### 4.2 TBD-1: the lists of the shipped build (#483, 2026-12-07)

The intake #483 read the tree of `main` at 196e9d0 on 2026-12-07, in the work tree of `issue/483`, which was cut from `origin/project/15` at 1e62c49. `git diff --stat origin/main HEAD -- cmd internal extension schema test` is empty there, so the code is the code of `main`. The preconditions: `gh issue view <n> --json state` gave `CLOSED` for each of #425, #404, #370, and #369, and the correction list of #479 (PR #589, merged into `project/15`) ends with `BASE: agrees`. The intake proposes, and the person decides. A `file:line` below is a place on `main` at 196e9d0.

**Part 1. The tools.** `toolTable` has 22 tools (`internal/daemon/tools.go:84-278`), and `buildTools` leaves out a tool whose switch is off (`:285-299`). The command, with the tagged build in a temporary root, as `make toolsize` runs it:

```sh
go build -tags lbatest -o <bin>/lba ./cmd/lba && go build -o <bin>/probe ./test/probe
printf '[{"method":"tools/list"}]' > <dir>/calls.json
LBA_TEST_ROOT=<root> LBA_TEST_CHROME_HOME= <bin>/probe --calls <dir>/calls.json -- <bin>/lba mcp [--screenshots] [--dev-tools] \
  | jq -r 'select(.name=="tools/list") | .raw | fromjson | .result.tools | "\(length) " + (map(.name) | join(","))'
```

A config key goes on through the file `<root>/config/config`. The output of 2026-12-07:

```
no flag, no file:                 17 act,browser_launch,browser_status,clipboard,downloads_list,file_upload,find,form_fill,hand_over,navigate,page_text,read_page,tab_add,tab_close,tab_list,tab_open,wait_for
--screenshots:                    18 the 17 and screenshot
--dev-tools:                      20 the 17 and console_read,network_read,record_gif
eval_js = true:                   18 the 17 and eval_js
launch = false:                   16 the 17 with no browser_launch
--screenshots --dev-tools, eval_js = true: 22
```

| Tool | Switch that puts it in the list | `tools.go` | Spec place |
|---|---|---|---|
| `browser_status` | none | `:85` | 17.1 (`:661`) |
| `browser_launch` | `launch` (a config key with no flag; the default is true) | `:87` | 17.1 |
| `tab_open` | none | `:95` | 17.1 |
| `tab_close` | none | `:101` | 17.1 |
| `tab_list` | none | `:102` | 17.1 |
| `navigate` | none | `:104` | 17.1 |
| `page_text` | none | `:113` | 17.1 |
| `read_page` | none | `:122` | 17.3 (`:1004`) |
| `find` | none | `:132` | 17.3 |
| `act` | none | `:141` | 17.3, with `type_secret` in 17.4 and the three chords in 17.5 |
| `form_fill` | none | `:164` | 17.5 (`:1765`) |
| `file_upload` | none | `:174` | 17.5 |
| `screenshot` | `screenshots` (the key, or the flag `--screenshots`; the default is false) | `:186` | 17.3 |
| `console_read` | `dev_tools` (the key, or the flag `--dev-tools`; the default is false) | `:195` | 17.5 |
| `network_read` | `dev_tools` | `:207` | 17.5 |
| `record_gif` | `dev_tools` | `:218` | 17.5 |
| `wait_for` | none | `:227` | 17.3 |
| `hand_over` | none | `:239` | 17.4 (`:1332`) |
| `clipboard` | none | `:248` | 17.5 |
| `downloads_list` | none | `:259` | 17.5 |
| `eval_js` | `eval_js` (a config key with no flag; the default is false). Each call also needs "Page scripts" of the side panel. | `:268` | 17.5 |
| `tab_add` | none | `:277` | 17.4 |

The eight lists of gate step SIZE are in the correction list of #479 (`docs/M5_ISSUE_DRAFTS.md`, "The output of `make toolsize`"): 17 to 22 tools, 2,387 to 2,974 tokens.

**Part 2. The config keys.** The command: `sed -n '178,207p' internal/config/config.go` (`setKey`), with the flags at `:69-73` and the defaults at `:24`, `:29`, and `:87`. The file is `config` in the config folder (`paths.ConfigPath`, `internal/paths/paths.go:86`), with one `key = value` in each line. A value is `true`, `false`, an integer, or a text in double quotes (`config.go:41-42`).

| Key | Type | Default | Flag of `lba mcp` |
|---|---|---|---|
| `profile` | text | none: no choice of a profile | `--profile` |
| `launch` | true or false | true | none |
| `screenshots` | true or false | false | `--screenshots` |
| `dev_tools` | true or false | false | `--dev-tools` |
| `eval_js` | true or false | false | none (M4 plan D17) |
| `quiet_ms` | integer, 0 to 10000; a larger value becomes 10000 with a warning (`:104-107`) | 1500 | `--quiet-ms` |
| `secrets_file` | text | none: `accounts.md` in the config folder (`paths.go:105`) | none |

Seven keys. An unknown key gives a warning (`:204-205`). The flag `--client-name` has no key (`:73`).

**Part 3. The error codes.** `errorCodes` has 37 codes (`internal/proto/envelope.go:172-210`), and `ERROR_CODES` of `extension/src/proto.ts:6-44` has the same 37. The commands:

```sh
sed -n '/^var errorCodes/,/^}/p' internal/proto/envelope.go                  # the 37 names
rg -n -A3 'proto\.MustError\(proto\.Code' internal cmd -g '!*_test.go'       # each code that the daemon makes, with its source
rg -n -A8 'code: "[a-z_]+"' extension/src -g '!proto.ts'                     # each code that the extension makes, with its source
```

The daemon makes 17 codes and the extension 26, and 8 of them come from both. The daemon passes each code of the extension on to the client. The native host makes no code.

| Code | Layer that returns it | Source | Place |
|---|---|---|---|
| `no_browser` | daemon | `builtin` | `internal/daemon/choice.go:225` |
| `launch_failed` | daemon | `builtin` | `internal/daemon/tool_launch.go:469`, `:475`, `:481` |
| `extension_missing` | daemon | `builtin` | `tool_launch.go:456` |
| `ambiguous_browser` | daemon, extension | `builtin` | `choice.go:258`, `tool_launch.go:448`; `extension/src/prompt_router.ts:280` |
| `stale_ref` | extension | `builtin` | `extension/src/cdp_errors.ts:52` |
| `covered` | extension | `builtin` | `extension/src/locate.ts:103` |
| `site_not_allowed` | extension | `user` | `extension/src/checks/site.ts:32` |
| `site_blocked` | extension | `user` or `organization`, the source of the list item | `extension/src/checks/block.ts:17` |
| `user_has_control` | extension | `builtin` | `extension/src/checks/state.ts:19` |
| `not_attachable` | daemon, extension | `builtin` | `internal/daemon/urlcheck.go:35`; `cdp_errors.ts:35`, `:44` |
| `unknown_tab` | extension | `builtin` | `extension/src/dispatch.ts:278` |
| `dialog_open` | extension | `builtin` | `dispatch.ts:477`, `:480` |
| `use_type_secret` | extension | `builtin` | `extension/src/tools/act.ts:304` |
| `secret_not_found` | daemon | `user` | `internal/daemon/tool_secret.go:138` |
| `secret_site_mismatch` | daemon, extension | `builtin` | `tool_secret.go:151`; `extension/src/secrets.ts:24` |
| `secrets_unsafe` | daemon | `builtin` | `tool_secret.go:143` |
| `secret_attempts` | extension | `builtin` | `secrets.ts:33` |
| `secret_visible` | extension | `builtin` | `secrets.ts:42` |
| `secret_declined` | no layer: the code is only in the lists | none | `envelope.go:141`, `proto.ts:25` |
| `debugger_detached` | daemon, extension | `builtin` | `internal/daemon/events.go:75`; `cdp_errors.ts:210` |
| `policy_restricted` | extension | `organization` | `cdp_errors.ts:13`, `:20`, `:28` |
| `timeout` | daemon, extension | `builtin` | `choice.go:284`, `:290`; `extension/src/load_wait.ts:17`, `dispatch.ts:296`, `:307` |
| `bad_args` | daemon, extension | `builtin` | `internal/daemon/args.go:218`, `choice.go:273`, `:278`; 23 places of `extension/src`, for example `tools/act.ts:86` |
| `repeated_failure` | daemon | `builtin` | `internal/daemon/loop.go:296` |
| `protocol_mismatch` | daemon, extension | `builtin` | `internal/daemon/version.go:17`; `dispatch.ts:269` |
| `extension_asleep` | daemon | `builtin` | `choice.go:263` |
| `protected_action_declined` | extension | `builtin`, `user`, or `organization`, the highest source of the rules of the prompt | `extension/src/checks/protected.ts:61` |
| `path_blocked` | daemon | `builtin` | `internal/daemon/tool_upload.go:56` |
| `tab_hidden` | no layer: the code is only in the lists (spec `:1213`) | none | `envelope.go:151`, `proto.ts:35` |
| `bind_declined` | daemon | `user` | `tool_launch.go:462` |
| `navigate_failed` | extension | `builtin` | `extension/src/nav_method.ts:51` |
| `cdp_error` | daemon, extension | `builtin` | `internal/daemon/tool_gif.go:124`, `result.go:667`; 8 places of `extension/src`, for example `cdp_errors.ts:147` |
| `stopped` | extension | `builtin` | `dispatch.ts:316` |
| `declined` | extension | `user` | `extension/src/tools/tabAdd.ts:80` |
| `script_off` | extension | `user` | `extension/src/page_scripts.ts:15` |
| `not_recording` | extension | `builtin` | `extension/src/tools/recordGif.ts:23` |
| `clipboard_denied` | extension | `builtin` | `extension/src/tools/clipboard.ts:28` |
| `tool_blocked` (M5, #480 and #491) | daemon | `user` or `organization` (S15) | Not on `project/15` on 2026-12-07: #480 adds it. |
| `file_access_off` (M5, #480 and #496) | extension | `builtin` (S16, AM11) | Not on `project/15` on 2026-12-07: #480 adds it. |

Two notes for #508. (1) No non-test file of `cmd`, `internal`, or `extension/src` makes `secret_declined` or `tab_hidden`, so the reference states each as "not returned by this build". (2) A "Not allowed" answer of Chrome to `DOM.setFileInputFiles` gives `bad_args` and not a code of its own (row 1 of section 4.3).

**Part 4. The manifest permissions.** The command: `jq -r '.permissions[]' extension/manifest.json` (`extension/manifest.json:11`). Fourteen permissions, no host permission, and no `activeTab` (the fact row of #479).

| Permission | The tool or the feature that needs it |
|---|---|
| `debugger` | Each tool that reads or changes a page: each CDP command goes through `chrome.debugger` (`extension/src/cdp.ts`). |
| `nativeMessaging` | The link to `lba host` (`extension/src/native.ts`). |
| `tabs` | The agent tabs: `tab_open`, `tab_close`, `tab_list`, `tab_add`, `navigate`, and the URL and the title of each result header. |
| `tabGroups` | The agent tab group and its label (`extension/src/group.ts`). |
| `sidePanel` | The side panel. |
| `storage` | The site answers, the pairing state, and the session state (`extension/src/store.ts`, `perm_store.ts`). |
| `alarms` | The retry of the native port every 30 seconds (`extension/src/worker.ts:164-168`, `native.ts:17`). |
| `webNavigation` | The follow of a new tab, the rules of a history move, and the block of a navigation (`new_tab.ts`, `tab_safety.ts`, `block_rules.ts`). |
| `contextMenus` | The menu item "Stop agent" of the kill switch (`extension/src/stop.ts`). |
| `notifications` | The notification of a handover (`extension/src/notification.ts`; M2.2 plan D65). |
| `declarativeNetRequest` | The session rules of the block lists (`block_rules.ts`; M2.2 plan D45). |
| `downloads` | The hold of a download, and `downloads_list` (`extension/src/downloads.ts`; M2.2 plan D40). |
| `clipboardRead` | `clipboard` `read` (#528, AM85 of the M4 plan). |
| `offscreen` | The offscreen document of `clipboard` `read` (`extension/src/clipboard_read.ts`; #528). |

### 4.3 The proposals of #483 (2026-12-07)

One row for each check of TBD-2, for each issue with the label `m3-finding` (14, read on 2026-12-07 with `gh issue list --label m3-finding --state all --json number,title,state,body,labels --limit 200`), for each line of "Scope for M4" of `test/acceptance/M3.md` (`:2367-2412`) that M4 did not close, for each client limit (`:2345-2350`), for each M5 row of the M4 intake (`docs/M4_PROJECT_PLAN.md`, sections 2.7 and 4.1), for the tool names (D10), and for each other M3 or M4 output that the read found. Section 4.5 has the rows of the T8 tools and of gate step G3. A proposal is an M5 issue, a later milestone, or no issue. "Q<n>" is a question of section 4.6. `M3.md` and `M4.md` are the files of `test/acceptance/`, and "the drafts" is `docs/M5_ISSUE_DRAFTS.md`.

On 2026-12-07 board P14 has 93 items, each Done, and no open issue has the label `found-by:INV`. The repository has no label `found-by:gate`. The open issues that M4 found are outside the board (rows 31 to 33).

| # | Item | Source | Evidence | Proposal | Reason |
|---|---|---|---|---|---|
| 1 | TBD-2: `file_upload` and the "Not allowed" answer of Chrome (#496) | The `file_upload` handler of #404 | The handler is `extension/src/tools/fileUpload.ts:123-137`. `setFiles` (`:69-79`) sends `DOM.setFileInputFiles` (`:71`) and turns a `cdp_error` into `bad_args` with the message "Chrome refused DOM.setFileInputFiles." and the fix "Check that the file exists, then call file_upload again." (`:39`, `:74`; the test at `extension/test/file_upload.test.ts:596-604`). No file of `extension/src` has `isAllowedFileSchemeAccess`. | No new issue. #496 adds the check as its draft says: the first line of the function of `withCall` (`:124`), before `targetOf` (`:126`, which calls `refTarget`, `extension/src/tools/act.ts:154-157`). One change of the draft (Q2): the check `{"kind": "check", "what": "ax", "in": "window", "lacks": "wants to upload"}` of the row `A17-off` (the drafts, `:4032`) becomes `{"kind": "check", "what": "ax", "in": "window", "absent": true}`. | M4 returns no code of its own for the case, so #496 changes what its draft names. The M4 fix #559 made an `ax` check with `lacks` fail on a read with no row of its scope (`axVerdict`, `test/gate/gaterun/checks.go:346-354`; `test/README.md:1238`). After `file_access_off` no prompt opens, so no extension window is there, and the check as written fails. The contract (S16) does not change. |
| 2 | TBD-2: the policy file and the tool table (#491) | `internal/policy/policy.go`, `internal/daemon` | Six section kinds and `kindUnknown` (`policy.go:62-70`, `sectionOf` at `:177-195`): the lines of a672bd5, so M4 added no section. `newDaemon` calls `buildTools` (`internal/daemon/lifecycle.go:198`, `tools.go:285`), and `run` calls `loadPolicy` one time after it (`lifecycle.go:152`, `internal/daemon/policy.go:48`), as the draft of #491 says (the drafts, `:3048`). | No new issue. #491 works as written: `bannable()` of its draft reads `toolTable`, so each of the 22 names is a valid item, also a tool that a switch turned off. One line for the documents (Q3): a ban of `clipboard` does not cover the copy, cut, and paste chords of `act` `key` (#419). | M4 moved no policy code. The ban is by tool name in `breakLoop`, and the chords are an action of the tool `act`. A change of S15 for the chords is a question for the person. |
| 3 | #404 `file_upload` | `m3-finding`; "Scope for M4", part 1 (`M3.md:2373`) | CLOSED on 2026-12-07. Gate step T23R of M4: `t23-file` passed in the four cells (`M4.md:532`). | No issue. | The M4 tool. #496 adds the M5 check (row 1). |
| 4 | #416 `clipboard` | `m3-finding`; part 1 (`M3.md:2374`) | CLOSED on 2026-12-07. T23R: `t23-clipboard` passed in the four cells (`M4.md:532`). | No issue. | The M4 tool. |
| 5 | #458 an `act` on a StaticText ref gave `covered` | `m3-finding`; part 2 (`M3.md:2386`) | CLOSED on 2026-12-03 (PR #460, in M3). | No issue. | Fixed. |
| 6 | #462 a download hold asked for old items of the history | `m3-finding`; part 2 (`M3.md:2385`) | CLOSED on 2026-12-07 (M4 draft D5, the row `D5-history`). | No issue. | Fixed in M4. |
| 7 | #464 the prompt window hid "Always allow" and "Decline" | `m3-finding`; part 2 (`M3.md:2380`) | CLOSED on 2026-12-07 (M4 draft D1, the images `d1-site-window` and `d1-long-window`). | No issue. | Fixed in M4. A stranger meets the site prompt in the first session, and each button is now in view. |
| 8 | #465 the profile list is empty with no fix text when macOS refuses the read of `Local State` | `m3-finding`; part 2 (`M3.md:2381`); the M4 intake, "Later milestone: M5" (`docs/M4_PROJECT_PLAN.md:134`) | OPEN, on board P13. `M3.md:2241` has the event of gate step G-C. | M5 issue: it exists, #497 (draft A18; D29, AM63). No new draft. | A defect that a stranger meets at the first pick. The M4 intake did not take it, so the condition of D29 for a drop is not met. #465 itself stays open until #497 merges (Q11). |
| 9 | #466 an `act` on a part of a native date input gave `covered` | `m3-finding`; part 2 (`M3.md:2382`) | CLOSED on 2026-12-07 (M4 draft D2). | No issue. | Fixed in M4. |
| 10 | #467 a cancelled call kept its tab busy | `m3-finding`; part 2 (`M3.md:2383`) | CLOSED on 2026-12-07 (M4 draft D3, the control `cancel`). | No issue. | Fixed in M4. |
| 11 | #468 the CAPTCHA check missed a widget that renders after the load | `m3-finding`; part 2 (`M3.md:2384`) | CLOSED on 2026-12-07 (M4 draft D4). | No issue. | Fixed in M4. |
| 12 | #469 `t23-canvas` needs `screenshot`, which is off in the default list | `m3-finding`; part 1 (`M3.md:2375`) | CLOSED as not planned on 2026-12-03 (Q1 of #402). A recorded limit of the default list (`M4.md:547`). | No issue. A line for the limits page (#507): with the default settings the agent cannot read a canvas, and `--screenshots` or `screenshots = true` turns `screenshot` on (Q5). | A setting, not a defect. The draft of #507 names `screenshots` as a choice of the client entry (the drafts, `:5971`) and has no line for this limit. |
| 13 | #470 `clientrun` gave `model_error` to a lost browser, a prompt, and a hosted 429 | `m3-finding`; part 2, harness (`M3.md:2390`) | CLOSED on 2026-12-07 (M4 draft D6; gate step HARN, `M4.md:736`). | No issue. | Harness, fixed in M4. The stranger test does not use `clientrun` (AM26). |
| 14 | #471 the `clientrun` measures missed a frame click and a retry | `m3-finding`; part 2, harness (`M3.md:2391`) | CLOSED on 2026-12-07 (M4 draft D7; HARN). | No issue. | Harness, fixed in M4. |
| 15 | #472 `CC4-redirect` failed once at `scratch start` | `m3-finding`; part 2, harness (`M3.md:2392`) | CLOSED on 2026-12-07 (M4 draft D8; HARN). | No issue. | Harness, fixed in M4. |
| 16 | #476 the harder set in a cell with a second hosted model | `m3-finding` (filed after #370) | CLOSED on 2026-12-07. Gate step HOST2 ran on 2026-12-06: both cells passed 5 of 5, also with the set HARD2, so the tasks do not separate the two hosted models (`M4.md:818-820`). The record says: "A later issue writes harder tasks." (`:956`). | A later milestone (Q12). | A test set for models. It is no part of the packaging, and no stranger meets it. |
| 17 | The link URL on `read_page` items | Part 3 (`M3.md:2396`) | No run failed for want of a URL (`M3.md:2358`). The M4 intake: no issue. | A later milestone, with no M5 issue. | No evidence of a need, and M5 adds no tool and no result key (plan 10.3, SIZE). |
| 18 | An echo of the target in the `act` result | Part 3 (`M3.md:2397`) | No run shows an `act` on a wrong item (`M3.md:2359`). | A later milestone, with no M5 issue. | As row 17. |
| 19 | A snapshot diff | Part 3 (`M3.md:2398`) | The `act` results are under 1,500 bytes (`M3.md:2360`). | A later milestone, with no M5 issue. | As row 17. |
| 20 | A page-level wait for a network idle | Part 3 (`M3.md:2399`) | 2 late changes in 228 measured acts (`M3.md:2361`). | A later milestone, with no M5 issue. | As row 17. |
| 21 | `wait_for` until a text is gone or an element is hidden | Part 3 (`M3.md:2400`) | No task needed it (`M3.md:2362`). | A later milestone, with no M5 issue. | As row 17. |
| 22 | A screenshot of a region, or a zoom | Part 3 (`M3.md:2401`) | No grid run had `screenshot` on (`M3.md:2363`). | A later milestone, with no M5 issue. | As row 17. |
| 23 | The part of `form_fill` that #403 left out: `<select multiple>`, and date, time, and color inputs | Part 3 (`M3.md:2403`); Q6 of #402 | No M3 task has such a field in a form, and `act` operates a date field since #466. | A later milestone, with no M5 issue. | As row 17. The reference of #508 states the field kinds that `form_fill` takes, from the code. |
| 24 | Each other line of parts 1 to 3: `downloads_list`, the date picker, the hash for the quiet wait (#521), and `form_fill` (#403) | Parts 1 and 3 (`M3.md:2376`, `:2402`, `:2403`) | Each has its M4 issue, closed with #425, or failed no task. | No issue. | Closed by M4. |
| 25 | The six inputs that #370 weighed with no issue | "Weighed, with no issue" (`M3.md:2405-2412`) | The M4 intake gave each "No issue" (`docs/M4_PROJECT_PLAN.md:157-162`). | No issue. | As #370 and #402. None is a part of the install or of the first session. |
| 26 | Hermes: its MCP circuit breaker answers each call itself for about 60 seconds after 3 error results in a row | Client limits (`M3.md:2349`) | The 4 Hermes rows of T9 in gate step G-A (`M3.md:209-212`). | No issue. A line for the limits page (#507) and for the Hermes entry of the quick start (#505) (Q5). | A limit of the client (section 4.1, fact 4). The drafts of #505 and #507 do not have the line yet: a search of the drafts, `:5499-6174`, for "circuit" and "60 seconds" finds nothing. |
| 27 | Hermes: with its default mode some models send `args` in place of `arguments`, and Hermes drops the key with no word | Client limits (`M3.md:2350`) | 8 runs, each with the model error as its cause. | No issue. A line for the limits page (#507) and for the Hermes entry (#505) (Q5). | As row 26. |
| 28 | The tool names in the fix texts (D10, research A4) | "Tool names and tool size" of #353 (`M3.md:894`, the table at `:1134-1143`) | Each client shows the model each LBA name with a prefix, `mcp__lba__<tool>` (H5, K2; `M3.md:903`), with 0 dropped tools and 0 name matches in the six rows. No T8 or T9 run failed for a bare name in a fix: 59 of the 60 T8 runs of record passed, the one failure is the `args` slip of row 27 (`M3.md:167`, `:185`), no run had `repeated_failure`, and `claude-sonnet` went on after 2 `bad_args` in each `t8-form` run (`M3.md:189`). In T9 each Claude Code run reached the fourth call, and each Hermes run stopped at the limit of row 26 (`M3.md:206-218`). | No issue and no change: the fix texts keep the bare tool names. | The condition of D10 for a change (a client shows a prefix, and a T8 or T9 run failed for it) is met only in its first half. The P1 names of M4 are in no M3 run, and T23R, P, and HOST2 of M4 passed with them (`M4.md:532`, `:627`, `:818`). |
| 29 | The saved tab groups: Chrome saves each agent group as a saved tab group, with a button on the bookmarks bar | Gate step G-C (`M3.md:2302-2303`); spec 17.1, "Saved groups" (`:853-866`) | After G-C the real profile had 15 saved groups `disconnected · m3c-<cell>`, and the agent removed each by hand with "Delete group". The spec accepts the behavior, and by the Chromium source a saved group can sync with the account (`:864`, not tested live). | No issue. A line for the uninstall guide (#506), for the privacy statement, and for the limits page (#507) (Q4). | A behavior of Chrome that no extension API changes (spec `:866`). It is a trace of LBA in the profile of a stranger, and UC10 and UC12 name each trace and each stored value. The drafts of #506 and #507 have no line for it: a search of the drafts, `:5708-6044`, for "saved" with "group" finds nothing. |
| 30 | Chrome stopped one time in the grid of gate step G-C | `M3.md:2253` | The cause is not confirmed, and no crash report was found. Gate step P of M4 ran its five tasks in the real profile on 2026-12-06 with no stop (`M4.md:627`). | No issue. | One event with no cause and no second event. #370 filed no finding for it. |
| 31 | The M5 rows of the M4 plan: the file access setting of a packed extension, and an organization ban of a P1 tool | `docs/M4_PROJECT_PLAN.md:93`, `:97` | Both are in M5: UC19 with #496, and UC20 with #491 and #502. | No new issue. | Rows 1 and 2. |
| 32 | #580 a gate image of one window for a question about the whole screen ("Proposed for M5 or later; the person decides") | Gate step IMG of M4 (`M4.md:345`); the comment of the person on #580 | OPEN, outside the boards. | A later milestone (Q12). | Harness. The images of gate step IMG of M5 are of the side panel (plan 10.3), and none asks about the whole screen. |
| 33 | #564 and #577 (the gate harness), and the flaky tests #150, #151, #191, #192, #211, #233, #428, #536, and #555 | Found by M4 issues and by gate step G3 of M4 (`M4.md:1094-1103`; `docs/DEV_SETUP.md:521`) | Each is OPEN and outside the boards. With `GATE_BIN` on another folder, the rows `T25-windows` and `T25-one-window` of `make acceptance-m22-lifecycle` fail (#577). | A later milestone (Q12). A note for gate step G3 of M5: run `make acceptance-m22-lifecycle` with the default tool folder, or count the one rerun of #577. | Tests and harness. No stranger meets them. Gate step REL runs `make test`, so a flaky test can cost it a second run. |
| 34 | Spec 17.5, "Gate records": the records T23R, P, and HOST2 read `not run` | `BROWSER_AGENT_SPEC.md:2144-2146`, `:2155-2157` | `M4.md` has the three runs of 2026-12-06, each a pass (`:532`, `:627`, `:818`), and its part "Run of record" still says "Not run: P" (`:1103`). | No new issue. #515, which makes the spec say what is true, also sets these three records to their runs (Q10). | UC25 wants that the next milestone starts from true text. The draft of #515 does not name these lines. |

### 4.4 The client entries (#483, 2026-12-07)

The entries that #369 wrote into `docs/DEV_SETUP.md` (`:117-192`), each with the run that verified it, and the entry for the quick start, changed only in the path of the program (`~/.local/bin/lba`, D2). The server name of each entry is `lba`, so a client shows the tools as `mcp__lba__<tool>`, and no entry of #369 has another server name. #505 copies the entries from this table.

| Client | Server name | The entry that M3 verified | The run that verified it | The entry for the quick start | State |
|---|---|---|---|---|---|
| Claude Code | `lba` | `claude mcp add --scope user lba -- "$PWD/lba" mcp` (`docs/DEV_SETUP.md:124`) | Gate step G-C of M3, 2026-12-02, steps 6 and 7 (`test/acceptance/M3.md:2238-2242`; `docs/DEV_SETUP.md:127`): the command added the entry, `claude mcp list` showed `lba: <folder>/lba mcp - ✔ Connected`, and a `claude -p` call of `browser_status` through the entry gave `paired: true` after the profile pick. The client of the M3 runs is Claude Code 2.1.333 (`M3.md:164-165`). | `claude mcp add --scope user lba -- "$HOME/.local/bin/lba" mcp` | The form is verified, with the path of a build folder and with `lba` itself as the command. With the path `~/.local/bin/lba`: not verified. Gate step S1 is its first run. |
| Claude Code, a run with `-p` | `lba` | `claude -p "<prompt>" --mcp-config <file> --strict-mcp-config --allowedTools "mcp__lba__*" --tools "" --no-chrome`, with the file `{"mcpServers": {"lba": {"command": "<full path>", "args": ["mcp"]}}}` (`docs/DEV_SETUP.md:132-136`) | The spikes K2 and K3 of 2026-12-01 and each Claude Code run of M3 (`:138-143`). With no `--allowedTools`, Claude Code denies each LBA call (`:139`). In each of these runs the `command` of the file was a wrapper that keeps a copy of the output, so "a file whose `command` is `lba` itself is inferred from that form, and it is unverified" (`:141`). | The same line, with the file `{"mcpServers": {"lba": {"command": "/Users/<you>/.local/bin/lba", "args": ["mcp"]}}}`, or with no `--mcp-config` and the user entry of the row above | The flags are verified. A file with the path `~/.local/bin/lba` as its `command`: not verified. The stranger test runs `claude -p` on the user entry of the row above (#511, AM26). |
| Hermes | `lba` | In `~/.hermes/config.yaml`: `mcp_servers:`, then `lba:`, then `command: /full/path/to/browser_agent/lba` and `args: ["mcp", "--client-name", "hermes"]` (`docs/DEV_SETUP.md:171-176`) | Verified 2026-12-01 on `lba` with Hermes `ae2a81c` (the spikes H1, H2, and H3; `:167`): the keys under `mcp_servers`, the `args` list form, `--client-name`, and the command `hermes chat -Q -q "<prompt>" -t lba` (`:184`). `hermes mcp test lba` listed the 13 tools (H5, `:186`). Each M3 run used the form through its template. In each run `command` was a wrapper, so an entry whose `command` is `lba` itself "is inferred from that form, and it is unverified" (`:180`). | `command: /Users/<you>/.local/bin/lba` (a full path with no `~` and no variable, `:181`) and `args: ["mcp", "--client-name", "hermes"]`, under `mcp_servers:` and `lba:` | The keys and the arguments are verified. With `lba` itself as `command`, and with the path `~/.local/bin/lba`: not verified, and no gate step of M5 runs Hermes (D26). The name `/reload mcp` of the draft of #505 has no run on `lba` (`:187`). Question Q6. |
| Another MCP client | `lba` | none | No run of a third client is on record. The form `lba mcp` over stdio, with no wrapper, is the form of `test/probe` and of each client of `gaterun`, with the tagged build (part 1 of section 4.2). | A stdio server with the name `lba`, the command `/Users/<you>/.local/bin/lba` (a full path), the one argument `mcp`, and no environment variable (`lba mcp` needs no `env` block, `:182`). A sample: `{"mcpServers": {"lba": {"command": "/Users/<you>/.local/bin/lba", "args": ["mcp"]}}}`. The flag `--client-name <name>` sets the name of the tab group. | not verified. The quick start says in plain words that many clients use this form and that the person reads the documents of the client (the draft of #505). |

The check of the hand-on to #505 (each entry row has the server name `lba` and the path `.local/bin/lba`):

```sh
awk '/^### 4.4 /,/^### 4.5 /' docs/M5_PROJECT_PLAN.md | rg '^\| (Claude Code|Hermes|Another MCP client)' \
  | awk -F'|' '{ name = ($3 ~ /`lba`/); path = ($6 ~ /\.local\/bin\/lba/); print $2 ":" (name && path ? " ok" : " FAIL") }'
```

It prints four lines, each with `ok`.

The client versions on record, for the support list of #505: Claude Code 2.1.333 and Hermes `ae2a81c` (M3). The parts T23R, P, and HOST2 of `M4.md` name no client version.

One finding for #505. The table of the client entries in its draft (the drafts, `:5612`) says of the Claude Code entry "No run with `lba` is recorded. #483 confirms.", and the context of the same draft (`:5504`, corrected by #479) says that the file has the record of a verified run. The record is the first row above: `docs/DEV_SETUP.md:127` has a verified run with `"$PWD/lba"` and none with `"$HOME/.local/bin/lba"`. The intake did not change the draft or the body of #505 before the answer of the person (Q9; section 4.7 has the change).

### 4.5 The T8 tools and gate step G3 (#483, 2026-12-07)

One row for each tool that UC22 names (research, STE-18). By AM26 the stranger test uses the task file, the pages, the server, and the `claude` line of the client template, and it does not use `clientrun`.

| Tool | Place on `main` | Can #511 use it as it is in the guest | Proposal |
|---|---|---|---|
| The task file | `test/acceptance/m3/tasks/t8.json` (37 lines, 5 tasks) | Yes. Each prompt has the one placeholder `$base` and names "the MCP server lba". The ten rows of #511 (the drafts, `:6803-6884`) were compared with the file by a script on 2026-12-07: the checks of each row are equal to the `check` list of its task, and no check differs. | No issue. |
| The pages | `test/pages/m3/t8/` (9 files) | Yes, with the server. The files have inline scripts and no `src` attribute. The stage of #511 copies `test/pages` whole (the drafts, `:6603`). | No issue. |
| The page server | `test/server/main.go`, with the default address `127.0.0.1:8765` (`:37`). `make gate-run-tools` builds it with no tag (`Makefile:119-121`). | Yes. The tasks and gate step G-C use the same address. | No issue. |
| `clientrun` | `test/gate/clientrun/` | Not used (AM26). M3 landed a real-profile mode (#368): `real.go`, the flag `--real-profile` (`main.go:12-14`), and `make acceptance-m3-c` (`Makefile:231-235`). Gate step G-C of M3 and gate step P of M4 ran it (`M3.md:2208`, `M4.md:627`). So the sentence of #511 "The mode for a real profile of #368 is not on `project/13`" (the drafts, `:6542`) is not true on `main`. | No issue. Question Q7: does #511 change. |
| `auditcount` | `test/gate/auditcount/` | Not used: no line of the draft of #511 names it. | No issue. |
| The cell `claude-sonnet` | `test/acceptance/m3/cells.json:17-18`: the model `claude-sonnet-5-5`, `time_limit_s` 300, and the one mode `eager` | Yes. #511 takes the limit of 300 seconds and the model name (the drafts, `:6767`, `:6786`). | No issue. |
| The Claude Code client template | `test/acceptance/m3/clients/claude/client.json`, with `mcp.json` and `mcp-real.json` | In part. The `claude` line of the template is `claude -p <prompt> --mcp-config <file> --strict-mcp-config --model <model> --output-format stream-json --verbose --no-session-persistence --no-chrome --allowedTools mcp__lba__* --setting-sources "" --disable-slash-commands`, with `--tools ""` in the mode `eager` and an `env` block. The line of `t8_run.sh` in #511 (the drafts, `:6786-6788`) has no `--mcp-config` and no `--strict-mcp-config`, as its text says, and also no `--setting-sources ""`, no `--disable-slash-commands`, no `--tools ""`, and no `env` block. Each T8 run of record of M3 through Claude Code had `--tools ""` (`M3.md:164-165`), so M3 has no T8 record for a run with the built-in tools of Claude Code in the list. | No issue. Question Q8: #511 keeps its line, or takes `--tools ""`. |

**Gate step G3 (plan 10.3).** `make acceptance-m3-rows` is on `main` (`Makefile:187-188`). It runs `gate-awake`, `gate-preflight`, `gate-run-tools`, and then only `gaterun run --table test/acceptance/m3/rows --step g1`: no `clientrun`, so it starts no client and no model. In gate step G3 of M4 it gave 22 PASS and 0 FAIL on the final code (`M4.md:1066`). Not in G3: `acceptance-m3-a` (`Makefile:200`) and `acceptance-m3-b` (`:216`), which start clients and models; `acceptance-m3-c` (`:231`), which runs in the real profile with the person; and `m3-base` (`:259`), a record that is not kept runnable on the M4 code (Q5 of #402).

### 4.6 The known items and the questions for the person (#483, 2026-12-07)

**The three known items.**

1. The T8 record on the stand-in (spec `:273-274`) is no LBA run (research, A4). The same place now has the record of the T8 runs on LBA: gate step G-A of 2026-12-02 (`claude-sonnet` 10 of 10, `M3.md:165`) and gate step G-C of 2026-12-02 and 2026-12-03 (`claude-sonnet` 5 of 5 in the real profile, with the repeats that the person accepted, `M3.md:2289`, `:2333`). The intake starts from that record, and no first T8 run on LBA is needed before S1 (the answer of the person of 2026-12-07 on #479).
2. The stranger test needs a model credential in the guest, which the person puts there (D26). The M3 template of the cell `claude-sonnet` has no credential variable: its hosted endpoint passes only `USER` and uses the CLI login of the home (`test/acceptance/m3/clients/claude/client.json`, `endpoints.hosted`; `M3.md:933`, `:1145`). So the credential is a CLI login in the guest, or a variable in the file `~/.lba-stranger-env` that the helper of #511 reads (the drafts, `:6781`).
3. Gate step G3 of M5 runs only the M3 rows that need no model, through `make acceptance-m3-rows`. Section 4.5 confirms the target and lists each M3 target that is not in G3.

**The questions.** Each has the recommendation of the intake. A change of a draft is also a change of the body of its issue, and the orchestrator makes it after the answer.

- Q1. The proposed closes of TBD-1 and TBD-2, and the confirmation of TBD-3. Recommendation: approve.
- Q2 (#496, row 1). The check of the row `A17-off` for "no prompt" becomes `"absent": true` in place of `"lacks": "wants to upload"`. Recommendation: change the draft. No criterion and no contract text changes.
- Q3 (#491, #507, #508, row 2). A ban of `clipboard` in `## Block tools` does not cover the copy, cut, and paste chords of `act` `key`. (a) The limits page and the user guide say so. (b) #491 also refuses the three chords when `clipboard` is banned, which changes S15. Recommendation: (a).
- Q4 (#506, #507, row 29). The saved tab groups. The uninstall guide gets the step "delete each saved tab group of LBA", and the privacy statement and the limits page say that Chrome saves each agent group with its title and its tabs, and that a saved group can sync with the account of the person. Recommendation: add the lines. The sync part is from the Chromium source and not from a run, so the lines name that source.
- Q5 (#505, #507, rows 12, 26, and 27). The two limits of Hermes and the canvas limit of the default tool list get their lines in the limits page, and the Hermes entry of the quick start names the two limits of Hermes. Recommendation: add the lines. Section 4.1, fact 4, already says so for Hermes, and the drafts do not have them.
- Q6 (#505, section 4.4). The Hermes entry has no run with `lba` itself as its `command`, and M5 has no gate step with Hermes. The issue #483 wants the words "not verified" for such an entry, and AM56 wants no such words in a user document. (a) The quick start states the fact with its source: "This form ran with Hermes `ae2a81c` on 2026-12-01." (b) One `hermes mcp test lba` on the remote Mac, with the `lba` of `make build` as `command`, before gate step PUB: it needs no model and no Chrome. (c) The quick start marks the entry as not verified. Recommendation: (a), and (b) if the person wants the run.
- Q7 (#511, section 4.5). M3 landed the real-profile mode of `clientrun`. Does #511 change? Recommendation: only the sentence at the drafts, `:6542`. AM26 holds: the mode gives the client an entry of its own (`mcp-real.json`, through a wrapper), it needs the repository and a tagged helper in the guest, and its rule 1 gives each prompt to the person.
- Q8 (#511, section 4.5). The `claude` line of `t8_run.sh` has no `--tools ""`, and each T8 record of M3 has it. (a) #511 keeps its line: it is the form that a stranger runs, and S1 is the first T8 record of that form. (b) #511 adds `--tools ""`, the form of the record behind the bar of 90 percent. Recommendation: (a), with the sentence of the draft "the line of the M3 template without `--mcp-config` and `--strict-mcp-config`" corrected to name each flag that it leaves out.
- Q9 (#505, section 4.4). The state cell of the Claude Code row of the draft table ("No run with `lba` is recorded. #483 confirms.") becomes the state of section 4.4, and the state cell of the Hermes row follows Q6. Recommendation: correct the two cells.
- Q10 (#515, row 34). #515 sets the records T23R, P, and HOST2 of spec 17.5 to their runs of 2026-12-06, and corrects "Not run: P" in `test/acceptance/M4.md`. Recommendation: add the step to #515. The alternative is a commit of the person on `main`.
- Q11 (row 8). #465 is open on board P13 and is not on board P15. Recommendation: the rollup of P15 closes #465 with #497.
- Q12 (rows 16, 32, and 33). A later milestone for the harder tasks of #476, for #580, #564, and #577, and for the nine flaky tests. Recommendation: later, with the note of row 33 for gate step G3.

New issues re-enter Phase 5.5 and a new version of the sign-off page. The intake proposes no new issue, no new use case, and no new gate criterion, so the registry has no UC28. Approve, change, or drop each row.

### 4.7 The answer of the person (#483, 2026-12-07)

The person answered the halt comment of #483 on 2026-12-07: each recommendation of Q1 to Q12 of section 4.6 is approved ([the record of the answer](https://github.com/cleotev/browser_agent/issues/483#issuecomment-7499752511)). The answer covers what each question states and no more. It changes no decision of the plan (S15 stays), no use case, no chain claim, and no gate criterion of the epic #516, and it adds no issue. #483 then made each change below in `docs/M5_ISSUE_DRAFTS.md` and in the body of each issue that it names, so that each body again equals its section of the drafts.

| Q | The answer of the person (2026-12-07) | What #483 changed (a line is a line of the drafts after the change) |
|---|---|---|
| Q1 | Approved: the closes of TBD-1 and TBD-2, and the confirmation of TBD-3. | The table of section 4: TBD-1 and TBD-2 are closed on 2026-12-07, and TBD-3 stays closed. |
| Q2 | #496: the check of the row `A17-off` becomes `"absent": true`. | Draft A17, `:4032`, and the body of #496. No criterion changed. |
| Q3 | (a): the limits page and the user guide say that a ban of `clipboard` does not cover the copy, cut, and paste chords of `act` `key`. S15 does not change. | Draft B3, the row "What your MCP client can do around LBA" (`:5971`), and the body of #507. Draft B4, the row "Block a tool" (`:6095`), and the body of #508. The draft of #491 has no sentence that the answer makes false, so it did not change. |
| Q4 | #506, #507: add the lines on the saved tab groups, with the source named for the sync part. | Draft B2, the row "What stays in Chrome" of the uninstall guide (`:5814`), and the body of #506: the step "delete each saved tab group", with the run of 2026-12-03 as its source. Draft B3 and the body of #507: the privacy statement, the row "What the extension stores in Chrome" (`:5932`), and the new row "The tab groups that Chrome saves" of the limits page (`:5977`), each with the Chromium source named for the sync part. |
| Q5 | #505, #507: add the lines on the two limits of Hermes and on the canvas limit. | Draft B1, the paragraph below the table of the client entries (`:5616`), and the body of #505: the two limits of Hermes. Draft B3, the new row "The default tools and the limits of a client" of the limits page (`:5972`), and the body of #507: the canvas limit and the two limits of Hermes. |
| Q6 | (a): the quick start states the fact with its source. No run on the remote Mac is ordered. | Draft B1 (`:5613`, `:5616`) and the body of #505: the sentence "This form ran with Hermes `ae2a81c` on 2026-12-01.", and no words "not verified" (AM56). |
| Q7 | #511: correct only the sentence on the real-profile mode. AM26 holds. | Draft CC8, `:6544`, and the body of #511. |
| Q8 | (a): #511 keeps its `claude` line, and the sentence that describes it names each flag that it leaves out. | Draft CC8, `:6769`, and the body of #511. The line of `t8_run.sh` did not change. |
| Q9 | #505: correct the two state cells of the table of the client entries. | Draft B1, `:5612` and `:5613`, and the body of #505, with the states of section 4.4. |
| Q10 | #515 gets the step: the records T23R, P, and HOST2 of spec 17.5 and "Not run: P" of `test/acceptance/M4.md` get their runs of 2026-12-06. | Draft B7 and the body of #515: one line of "In" (`:7504`), the new step 17 (`:7634`), and its one criterion (`:7672`). |
| Q11 | The rollup of P15 closes #465 with #497. | No text of a draft. The orchestrator writes the reference for #465 in the rollup. |
| Q12 | A later milestone, with the note of row 33 for gate step G3. | No text of a draft, and no change of the epic. The later milestone has: harder tasks for two hosted models (#476), #580, #564, #577, and the flaky tests #150, #151, #191, #192, #211, #233, #428, #536, and #555. The note for gate step G3 of M5: run `make acceptance-m22-lifecycle` with the default tool folder, or count the one rerun of #577. The orchestrator carries the note into the gate run. |

Three notes on the changes.

1. **The line numbers.** The changes add six lines to `docs/M5_ISSUE_DRAFTS.md` before its section "Base check (A0)": one after the old line 5971, one after 5975, one after 7501, two after 7630, and one after 7666. So a line of the drafts in sections 4.3 to 4.6 above, and a "line of this file" in the correction list of #479, is a line of the drafts at 19b0341, before these changes. Above 5971 a number of today is that number plus 1 to 6, by its place. A sentence that sections 4.3 to 4.6 quote from a draft is the sentence of before the answer.
2. **Not changed, because the answer does not state it.** (a) The table "Gate records" of spec 17.5 names section 10, "First pass bars", as a second place of the records T23R and HOST2. Step 17 of #515 has only the rows and the items of section 17.5 and the sentence of `test/acceptance/M4.md`. (b) The reads of gate step S1 after the uninstall guide are the five paths of #511 and of the part "Check" of `UNINSTALL.md`. No read looks for a saved tab group, and the Exit of chain claim CC8 did not change. (c) The headings `## 1.` to `## 7.` of `UNINSTALL.md` did not change: the step for the saved tab groups is in the part "What stays in Chrome".
3. **The user documents.** Each new sentence for a user document names its source in its sentence (a test run of LBA with its date, or the Chromium source) and has no words "not verified" or "not tested" (AM56). It names no decision, no ruling, and no milestone, as the criteria of #506 and #507 want.

## 5. Research (2026-11-30)

`docs/M5_RESEARCH_NOTES.md` has the research: eight lenses and one synthesis, with 190 findings, the contradictions A1 to A10, and 69 questions. No lens changed a repository file or posted to GitHub. One lens ran `Google Chrome --version` in the tart guest, against its task (STE-G1). It opened no window.

The facts that decide the most (each from the notes, with its source there):
1. A store item cannot be made to keep the present ID by a documented path. The documented path goes the other way: upload, then copy the public key of the store into the manifest (CWS-1). Forum reports say that a `key.pem` in the first upload keeps the ID, which gives the private key to Google (CWS-2). `allowed_origins` can hold two IDs (CWS-4).
2. On macOS, Chrome installs an extension for a stranger only from the store or by "load unpacked" (CWS-17).
3. A Homebrew formula cannot write the native messaging file, because its steps run in a sandbox (HB-7). A formula with a prebuilt binary and no bottle fails on a Mac with no Command Line Tools (HB-2). A bottle needs a build pipeline (HB-3). A cask sets the quarantine attribute (HB-4).
4. `curl` sets no quarantine attribute, and the ad hoc signature of the Go linker is sufficient for such a file (measured on macOS 27.0.1 only; HB-5, HB-6). So an install script gives one command for both parts of UC1 (HB-13).
5. While the repository is private, no channel reaches a stranger (HB-11).
6. `file_upload` fails on a store install, and the person cannot fix it with the present manifest. Chrome shows the "Allow access to file URLs" switch only for an extension that asks for file access, and `activeTab` is the smallest such permission (CWS-15, from Chromium source, not run).
7. The store counts local data as user data. It needs a privacy policy, a reason for each permission, and the data-use answers (CWS-10). The install dialog will say "Read and change all your data on all websites", because of `debugger` (CWS-8). A review takes days to weeks (CWS-7).
8. The program links `net/http` and `crypto/tls` through the MCP SDK, so "the binary has no network code" cannot be the proof of UC12 (PNN-3). The LBA code itself opens only Unix sockets (PNN-1), and the extension source has no network API (PNN-6).
9. The test of UC18 for a missing dependency entry exists (PNN-14). No shipped artifact holds `LICENSE` or `NOTICE` (PNN-17).
10. The build stamps no version. The version is the literal `0.1.0` in four files, and `lba` has no version mode (HB-16, CIC-12). With `-trimpath`, two builds give the same bytes (HB-17).
11. `lba unregister` removes only the registration file (CIC-3). No command reads an answer from the person.
12. A macOS guest (tart, macOS 26.6.2) is on this computer and already ran LBA gates with no person. A clean clone costs no download (STE-3, STE-10). `uidrive` can make the real clicks of a stranger there (STE-15). A forced install by policy is not an honest stand-in, and it hides the debugger bar (STE-12).
13. An update of the extension empties `chrome.storage.session`, which ends a Stop, each session answer, each mask, and each `ask_each` mode (TMS-23). By the documents, Chrome installs an update only when the worker is idle, and the native port holds the worker (CWS-13). No run shows the real timing (A1).
14. The version check is a strict pin. A store update with a new protocol version stops each call until the person upgrades `lba` (SWP-19).
15. A same-user program can speak to a daemon socket as a host, or to the extension as a host through a changed registration file, and then it skips each daemon-side protection (TMS-8, TMS-9; readings of the code, not runs). The spec accepts the same-user limit, and the threat model must state these two paths.
16. The repository has no user document at all: no README, no changelog, no privacy statement (FRE-13).

Base check of 2026-12-07 (#479): the correction list is in `docs/M5_ISSUE_DRAFTS.md`, section Base check (A0).

## 6. Phase 2 decisions (frozen 2026-11-30)

On 2026-11-30 the person answered "yes" to two questions: the registry and the decisions as recommended, and the board P15 at the start of Phase 5. So each recommendation below is the decision. The planner posts no issue without the word of the person.

"Person" in the last column marks a step or a ruling that only the person can make. "INV" marks a default that the investigation confirms.

### 6.1 Channels and release

| ID | Decision | Recommendation | Person |
|---|---|---|---|
| D1 | Extension channel | The Chrome Web Store, as an **unlisted** item. "Load unpacked" stays in the documents as the developer route and as the fallback while the review runs. | Opens the developer account (a fee, a fixed email, 2-Step Verification). |
| D2 | `lba` channel | An **install script**: `curl -fsSL <release URL>/install.sh \| sh`. It checks the platform (UC5), gets the arm64 binary of a GitHub release, checks its SHA-256, puts it at `~/.local/bin/lba`, and runs `lba register`. The same command upgrades. The documents also give the two-step form (download, read, run) and `go install` for a person who builds from source. No Homebrew tap in M5: a tap needs a bottle pipeline and a second command, and it cannot write the native messaging file. | Rules. |
| D3 | Release build | `make release` on the computer of the author, from a clean checkout of the tag, with `-trimpath`, a pinned Go toolchain, the version stamp, and no `lbatest` tag. A check builds two times and compares the bytes, and reads `go version -m` for the tag. `make package` makes the store zip from a clean `dist/`, with `key` removed, and with `LICENSE` and `NOTICE` inside. | — |
| D4 | Version | One file `VERSION` is the source. The build stamps it into `lba` (`lba version` prints the version, the commit, and the protocol version) and into the manifest and `package.json`. The first public version is `0.5.0`. A tag `v0.5.0` and a `CHANGELOG.md`. | — |
| D5 | Extension ID | **Adopt the ID of the store.** The person uploads a draft item early. The store makes the key and the ID. The contract issue then puts the public key of the store in `manifest.json`, so that the store copy and the unpacked copy have one ID, and the present ID `agmbedgicndepfbaimjnlidgbflgijio` retires. `allowed_origins` holds the new ID only. Reason: it is the only documented path, Google gets no private key, and one ID gives no second "browser" on the computer of the author. Alternative: `key.pem` in the first upload, which keeps the present ID if the forum reports are true. | Uploads the draft and reads the key. Rules on the ID. |
| D6 | Repository | Public at the release, after UC16 closes and before the store item goes to review (the privacy policy needs a public URL). | Changes the visibility. |
| D7 | Release order | (1) The code and the documents. (2) The security review. (3) The repository goes public, with the tag and the GitHub release. (4) Stranger test S1 in a clean guest: the script and "load unpacked", from the public documents. (5) The store item goes to review with deferred publish. (6) After the approval, stranger test S2 with the store item. M5 closes with S2. If the store refuses the item, the person rules. | Submits the item. Publishes it. |

### 6.2 The program

| ID | Decision | Recommendation | Person |
|---|---|---|---|
| D8 | Commands | New modes `version`, `doctor`, and `uninstall`. `register` and `unregister` stay as they are (the gate harness calls them). `register` warns when Google Chrome is not installed. A wrong first word prints a help text with each mode. | — |
| D9 | `lba uninstall` | Removes the registration file, the socket folder, `pairing.json`, and `pairing.lock`. Asks before it removes `audit.jsonl` and `recordings/`. With no terminal and no flag, it keeps them and says so. Flags: `--remove-logs` and `--keep-logs`. It removes the state folder when it is empty. It does not touch the config folder (the secrets file and the policy file are data of the person). It prints the steps that stay: remove the extension, the client entry, and the program file. | — |
| D10 | First-run texts | Each `fix` names the user and the steps in words and names no URL, no file, and no path (spec, Refusal text). `extension_missing` gets: "Ask the user to install the LBA extension in this Chrome profile and to run `lba register`." The side panel shows the reason that Chrome gives for a host fault and a link to the fault guide. `permissions: "site permissions (M2.2)"` in `browser_status` becomes `"site permissions"`. The bare tool names in the fix texts stay until M3 gives T8 data (A4). | — |
| D11 | Version skew | The strict protocol pin stays. Both `protocol_mismatch` texts name the release version of each side, the older side, and the step ("Ask the user to run the LBA install command again", or "to update the extension"). For this, the daemon hello gets `lba_version`. A release with a new protocol version publishes `lba` first and the extension second, by hand. A window of two protocol versions is deferred. | — |
| D12 | CI | None in M5. The gates and `make release` run on the computer of the author, as before. | — |
| D13 | Audit log (UC27) | A simple cap: at the start of a daemon, when `audit.jsonl` is over 50 MB, it becomes `audit.jsonl.1` (one old file kept). The privacy statement names both files. | Rules: build it, or only document the growth. |
| D14 | Extension update (UC26) | INV first, on the draft store item: when does Chrome install an update while the native port is open, and what does the person see. Default if the documents are right: no code, and the limits page says that an update comes with a Chrome restart and ends the session state. If a run shows an update in the middle of a session: an `onUpdateAvailable` handler holds the update while a client is connected. | — |
| D15 | Tool ban (UC20) | A seventh section `## Block tools` in `policy.md`, valid in the user file and in the organization file. The daemon enforces it alone: the tool leaves the tool list, and a call returns a refusal with the source. No wire change. The threat model states that the ban binds only a genuine `lba`. | — |
| D16 | `file_upload` on a store install (UC19) | INV first, on the draft store item. If Chrome shows the switch only with `activeTab`: add `activeTab` to the manifest (it shows no install warning), change the pin of rule R8 and of T17, and make `file_upload` return a fix that names the switch when it is off. If the person refuses `activeTab`: `file_upload` works only with "load unpacked", and the limits page says so. | Rules on `activeTab`. |

### 6.3 Privacy, security, and documents

| ID | Decision | Recommendation | Person |
|---|---|---|---|
| D17 | Proof of UC12 | Three parts. (1) A Go test: no package of LBA imports `net/http` or `crypto/tls`, and each dial is a Unix dial. (2) A TypeScript test: the extension source has no `fetch`, `XMLHttpRequest`, `WebSocket`, `sendBeacon`, `EventSource`, or `importScripts`. (3) INV, then one gate row: the release `lba` runs a session under `sandbox-exec` with the network denied. Also INV: `connect-src 'none'` in the manifest, added only if it breaks nothing. | — |
| D18 | Privacy text | "Of its own" means: LBA starts no connection that a tool call or the person did not ask for. The statement lists each file and each stored value, says that Chrome keeps its own traffic, and says that page content goes to the MCP client and can go to a hosted model. The same file is the privacy policy of the store item. | — |
| D19 | Threat model | A document `docs/user/SECURITY.md` from the review, with the three attackers, each claim with its test, and each limit. Before it, an investigation runs the two same-user paths of fact 15 and the storage-file question (TMS-G1) on a scratch Chrome. A path that a small change closes is fixed (for example: the host compares its first argument with the allowed origin). A path that stays is a recorded limit. | — |
| D20 | Documents | A root `README.md` with the quick start. `docs/user/` with `FAULTS.md`, `UNINSTALL.md`, `LIMITS.md`, `PRIVACY.md`, `SUPPORT.md`, `SECURITY.md`, `REFERENCE.md`, and `GUIDE.md`. `docs/DEV_SETUP.md` stays for developers and keeps its `Extension ID:` line. Plain language, as the other documents of the repository. | — |
| D21 | Support list | The list gives the tested versions (Chrome 158, macOS 26 and 27) and the minimum macOS 26, the oldest tested. The manifest minimum stays Chrome 125, and the list says that no run was below Chrome 156. | — |
| D22 | Key backup | Until D5 is done, the person makes one backup of `~/.config/lba/extension-key.pem` outside the computer. After the store ID is adopted, the old key has no use. | Makes the backup. |

### 6.4 Process and gates

| ID | Decision | Recommendation | Person |
|---|---|---|---|
| D23 | Branch and order | All M5 work goes on the branch `m5`, cut from `main` after `m4` merges. No M5 code issue starts before that. Exception: the steps of the person for D1 and D5 (the account and the draft upload) change no file and can go at once. The merge of `m5` into `main` stays with the person. | Merges. |
| D24 | Test levels | Spec 10.1 applies. The M5 rows go in `test/acceptance/m5/rows/`, and the record form is `test/acceptance/M5.md`. | — |
| D25 | Investigation | One investigation issue (gate step INV) runs first: the host through a linked path, a registration with no Chrome restart (A5), the four first-call cases, the text of Chrome for each host fault, the quarantine attribute and a quarantined copy, `sandbox-exec`, `connect-src`, the removal of the socket folder under a live host, the two same-user paths, and, on the draft store item, the update timing (A1), the file access switch (A2), an install over an unpacked copy, and what an uninstall of the extension removes. | Sees one Gatekeeper dialog during the quarantine row. |
| D26 | Stranger test | A new tart clone of the base image, with Chrome installed new, and no repository mount. A subagent follows only the public documents, with `uidrive` for each click. The guest has SIP off so that `uidrive` gets its grants with no person. LBA itself needs no macOS grant, so this does not change the product under test. The T8 pages and their server come from a read-only share of the test folder: they are the instrument of the test, not a part of the install. The client is Claude Code with a hosted model. A second subagent judges the record and each image. | Puts a model credential in the guest. |
| D27 | Earlier gates | G3 runs the M1, M2.1, M2.2, and M4 targets on the M5 code. The change of the extension ID (D5) and of the texts (D10, D11) updates each pin in the same issue that makes the change. | — |
| D28 | UC21 | Deferred. | — |

### 6.5 Decision from the M3 record (accepted 2026-12-02)

| ID | Decision | Recommendation | Person |
|---|---|---|---|
| D29 | #465: macOS refuses the read of `Local State` (section 4.1, fact 5) | **M5 takes #465**, as M3 proposes. If the intake of M4 (#402) takes it, M5 drops it. (1) `launch.ReadProfiles` keeps a refused read (`fs.ErrPermission`) apart from a missing or bad file. (2) The daemon hello gets the field `profiles_error` with the value `no_access` when the read is refused (a contract shape of #A1; protocol 5 changes anyway). (3) The pick of the side panel then shows the reason "macOS does not let LBA read the profile list of Chrome." and the step "Give Full Disk Access to the app that starts your MCP client: System Settings, Privacy & Security, Full Disk Access. Then start the client again." A new state of board H and its mockup go to you before the drafts change. (4) `browser_launch` with no record gives `launch_failed` with the fix "Ask the user to give Full Disk Access to the app that starts the MCP client, and then to start the client again." (5) `lba doctor` gets the check `profiles` with the same fix. It runs in Terminal, so it sees only the grant of Terminal, and a client app with no grant is a recorded limit. (6) The quick start, the fault guide, and the privacy statement name the grant and say why LBA reads `Local State`. (7) A new investigation row K14 in the guest: the read of `Local State` and the write of the registration file from Terminal with no Full Disk Access, the prompt of macOS if one shows, the smallest grant that is enough, and the grants of the context of `tart exec`. If K14 shows that macOS refuses the write too, #A3 halts for the person, because the install script (D2) then needs the grant first. (8) The stranger test records the grants of the context that starts the client. New link issue A18 in M-A. UC4 and UC23 get the words "or a missing macOS grant" (tag `changed`). The change re-enters Checks 6, 7, and 11 of Phase 5.5. Alternative: documents only (the quick start asks for Full Disk Access before the first use). | Rules on D29. Approves the new panel state. The person answered "ok to all" on 2026-12-02. AM63 has the details. |

## 7. Phase 3: the contract (approved 2026-11-30)

M5 changes the shared schema (`schema/messages.schema.json`), so the first issue of the board is the contract issue. It writes spec section 17.6, "M5 contract", from this section, with the schema, both codecs, and the fixtures. Each other issue has "Blocked by" the contract issue. `{{decision:store_extension_id}}` marks the one value that no plan can know: the ID that the store gives to the draft item (D5).

### 7.1 New shapes (`protocol_version` 5)

M4 moves `protocol_version` to 4. Each hello schema has `additionalProperties: false`, so a new hello field needs version 5.

| # | Shape | Text |
|---|---|---|
| S1 | Version | The file `VERSION` in the repository root holds one line, `MAJOR.MINOR.PATCH`. `0.5.0` is the first value. The Go build stamps it with `-ldflags -X` into a `var` (the `const serverVersion` of `internal/daemon/mcp.go:13` goes). `make build` writes it into `extension/manifest.json` and `extension/package.json`, and a test fails when the three differ. |
| S2 | Hello | `event_hello_daemon` and `event_hello_host` get the required string `lba_version`. `event_hello_extension` keeps `extension_version`. |
| S3 | Forward rule | Each side reads `protocol_version`, `lba_version`, and `extension_version` of a hello before it checks any other field, and it ignores a hello field that it does not know. So a later build with a new or changed hello field still gets `protocol_mismatch` from an older build, and not a parse error. AM13 has the mechanism. AM40 adds the rule for each other line. |
| S4 | `browser_status` | New keys `lba_version` (the daemon) and `host_version` (the host of the link, `null` with no link). `permissions` changes from `"site permissions (M2.2)"` to `"site permissions"`. |
| S5 | `protocol_mismatch` | One message form on both sides: `version mismatch: <side A> <release> (protocol <n>), <side B> <release> (protocol <m>)`, where a side is `the extension`, `the host`, or `the daemon`, in that order (AM9). The fix names the older side. Extension older: "Ask the user to quit Chrome and to start it again, so that Chrome updates the LBA extension." Daemon older than the extension: "Ask the user to run the LBA install command again, then to start the MCP client again." Host older than the daemon: "Ask the user to quit Chrome and to start it again." Daemon older than the host: "Ask the user to start the MCP client again." Source `builtin`. |
| S6 | `extension_missing` | Fix: "Ask the user to install the LBA extension in this Chrome profile and to run `lba register`." No fix names a URL, a file, or a path. |
| S7 | Modes of `lba` | `host`, `mcp`, `register`, and `unregister` do not change, except that `register` prints a warning when `/Applications/Google Chrome.app` is absent. New: `version`, `doctor`, `uninstall`. A wrong first word prints one line for each mode and exits 2. |
| S8 | `lba version` | Line 1: `lba <VERSION>`. Then `commit <hash or "none">`, `protocol <n>`, and `go <toolchain>`. Exit 0. |
| S9 | `lba doctor` | It only reads: it starts no Chrome, opens no socket, and writes no file. One line for each check: `ok`, `fault`, or `note`, then the name and the text, and for a fault a second line `fix:`. Exit 0 with no fault, else 1. The checks: the platform (macOS on arm64, macOS 26 or later); Google Chrome and its version (125 or later); the read of the Chrome profile list (`profiles`, D29, AM63); the registration file (it exists, it parses, its `path` exists and is this program, its origin is the extension ID); the extension in each profile of `Local State` (present, and its version); the state folder and the socket folder (owner and mode 0700, if present); the length of the socket path (the limit of 103 bytes); the config folder and the mode of the secrets file (if present); the two policy files (the four status values). |
| S10 | `lba uninstall` | Section 7.2. Flags: `--remove-logs`, `--keep-logs`, `--force`. |
| S11 | Registration file | `allowed_origins` holds one origin: `chrome-extension://{{decision:store_extension_id}}/`. The `key` of `extension/manifest.json` becomes the public key of the store item, so that the unpacked copy has the same ID. The ID `agmbedgicndepfbaimjnlidgbflgijio` retires, and each pin of it changes in that issue (`internal/install`, `docs/DEV_SETUP.md`, `test/gate/scratch/extid_test.go`, the M1 scripts and records that name it). |
| S12 | Release assets | A GitHub release `v<VERSION>` holds: `lba-<VERSION>-darwin-arm64.tar.gz` (the files `lba`, `LICENSE`, `NOTICE`), its `.sha256`, `install.sh`, and `lba-extension-<VERSION>.zip` (the "load unpacked" route, with `key`; AM7). |
| S13 | `install.sh` | A POSIX `sh` script with no `sudo`. Steps: stop with a message on a system that is not macOS, on a CPU that is not arm64, on a macOS before 26, and when Google Chrome is absent (exit 1, nothing written); get the archive and the checksum of the same release; stop when the SHA-256 differs; put `lba` at `~/.local/bin/lba` through a rename; run `~/.local/bin/lba register`; print the version, the absolute path, and the next two steps (the extension, the client entry). A second run is the upgrade. The script holds the release version that it installs. |
| S14 | Store package | `make package` cleans `extension/dist/`, builds, and makes the zip with `manifest.json` (no `key`), `dist/`, `panel.html`, `prompt.html`, `lba.css`, the icon, `LICENSE`, and `NOTICE`. The manifest gets an `icons` key, and the pin of `extension/test/manifest.test.ts:91` changes. The permission list does not change, except by D16. |
| S15 | `## Block tools` | A seventh section of `policy.md`, in the user file and in the organization file. An item is a tool name of the tool table. `browser_status` cannot be banned, and an unknown name counts in `_skipped`. The daemon leaves a banned tool out of the tool list and answers a call with the new code `tool_blocked`: message "the tool <name> is blocked", fix "Ask the user. A policy blocks this tool.", and the source `user` or `organization` (the organization wins). `browser_status` gets a fifth count key for the banned tools of each file. The lists of the hello do not change. |
| S16 | `file_upload` with no file access (D16, `TBD-2`) | If the investigation confirms research fact 6: the manifest gets `activeTab`, the pin of rule R8 and of T17 changes, and `file_upload` returns the new code `file_access_off` when `chrome.extension.isAllowedFileSchemeAccess` is false. Fix: "Ask the user to turn on \"Allow access to file URLs\" for the LBA extension on the Extensions page of Chrome." |
| S17 | Audit log | At its start, a daemon that holds the pairing lock renames `audit.jsonl` to `audit.jsonl.1` when the file is over 50 MiB. One old file stays. A daemon that already has the old file open writes to `audit.jsonl.1` until it ends. |
| S18 | Egress | `lba` dials and listens only on Unix sockets. The extension source uses no network API. The manifest gets `connect-src 'none'` only if the investigation shows that it breaks nothing. |
| S19 | The profile list in the hello (D29, AM63) | `event_hello_daemon` gets the optional key `profiles_error` with the one value `no_access`. The daemon sets it when the read of `Local State` fails with a permission error (`errors.Is(err, fs.ErrPermission)`: macOS gives "Operation not permitted" when the app that starts the client has no Full Disk Access). `profiles` is then `[]`. A missing or bad file gives no key, as today. The extension keeps the key for each client. When the union of the profile lists is empty and a live client has `profiles_error`, the pick shows state B9, else B8. |
| S20 | `launch_failed` for a refused read (D29, AM63) | `browser_launch` with no pairing record and a refused read of `Local State` returns `launch_failed` with the message "macOS refused the read of the Chrome profile data" and the fix "Ask the user to give Full Disk Access to the app that starts the MCP client (System Settings, Privacy & Security, Full Disk Access), to quit that app and to open it again, and then to start the client again.", source `builtin`. Each other read failure keeps "the Chrome profile data cannot be read" and "Set `profile` by hand.". |

### 7.2 End and failure rules

| # | Case | Rule |
|---|---|---|
| E1 | `lba uninstall`, the order | (1) Remove the registration file, so that Chrome starts no new host. (2) Ask about the logs. (3) Remove the socket folder. (4) Remove `pairing.json` and `pairing.lock`. (5) Remove the state folder if it is empty. A live host ends on its next scan of the folder, and it cannot make the folder again, because step 1 came first. |
| E2 | `lba uninstall` while a daemon runs | If a socket in the folder accepts a connection, the command names the count, says "Close each MCP client that uses LBA, then run `lba uninstall` again.", removes nothing, and exits 1. With `--force` it continues, and each live daemon then answers `no_browser`. |
| E3 | The logs | With a terminal on stdin and no flag, the command asks one question: "Remove the audit log and the recordings? [y/N]". With no terminal and no flag, it keeps them and prints their paths. `--remove-logs` and `--keep-logs` skip the question. The audit files are `audit.jsonl` and `audit.jsonl.1`. |
| E4 | A second `lba uninstall` | It prints "LBA is not installed for this user." and exits 0. |
| E5 | What `lba uninstall` never removes | The config folder and its files (`config`, `policy.md`, `accounts.md`), the organization policy file, the extension and its stored answers, the client entry, and the program file. The command prints one line for each, and `docs/user/UNINSTALL.md` has each step. |
| E6 | A run of `install.sh` over a live session | The rename leaves the old program open for each process that runs it. A live daemon and a live host continue with the old version. A new MCP client session starts the new daemon. The host stays old until Chrome starts again: with the same protocol the session works and `host_version` shows the old value, and with another protocol each call returns S5 with the fix "quit Chrome". |
| E7 | A stop of `install.sh` | A stop before the rename leaves the old install as it was. The script writes the download in a temp folder and removes that folder at each exit. |
| E8 | `lba register` again | It writes the file again with the path of the program that ran it. So a move of the program needs one `lba register`. |
| E9 | A hello with no `lba_version` | A build of protocol 4 or less. The version compare gives `protocol_mismatch`, and the message shows `unknown` for the release. |
| E10 | A ban of a tool that a client already listed | The daemon reads the policy at its start only, so the list of a session does not change. A call of a banned tool is refused in each case, also when a client calls a name that is not in its list. |
| E11 | The extension without the program | The panel shows board H (section 8). The worker tries the native port again every 30 seconds and at each press of "Try again". No call can arrive, so no error code applies. |
| E12 | An update of the extension | Per D14. The default: Chrome installs it at a Chrome start, the session state is empty then, and the limits page says so. |

### 7.3 Chain claims

Each claim is written from the far end. Phase 5 gives each claim one chain issue with its gate rows.

**CC1, install.** Claim: one command on a clean account makes a working LBA program that Chrome can start.
- Entry: a clean macOS arm64 account with Google Chrome, and the one command of the quick start. The minimal case: no `~/.local`, no Chrome data folder yet.
- Exit: after the extension is installed, the side panel shows no block "LBA program", `lba doctor` prints no fault, and the first `browser_status` of a client shows `lba_version` `0.5.0` and `host_version` `0.5.0`.
- Broken looks like: the script exits 0 and the panel shows H1 or H2, or `browser_status` returns `no_browser` for all time.
- Hops: the release asset -> `install.sh` (the platform, the checksum, the file) -> `lba register` (the path, the store origin) -> Chrome (starts the host) -> the host hello -> the daemon -> `browser_status`.

**CC2, version skew.** Claim: when the two sides have different protocols, each call says which side is older and what the person does.
- Entry: the release `lba` and an extension build with `protocol_version` 6 (a gate build), then the opposite. The minimal case: a hello that also has one unknown field.
- Exit: each tool call returns `protocol_mismatch` with both release versions in the message and the S5 fix of the older side, and the panel shows V1 or V2.
- Broken looks like: a parse error, `no_browser`, or a fix that says "rebuild".
- Hops (corrected by AM45): two paths to the MCP result. The hello path, when the daemon was live before the native port opened: the extension hello -> the host (relay) -> the daemon (S3, then the compare) -> the MCP result. The response path, when the daemon started later: the daemon hello and the inner `browser_status` with `v` -> the compare of the extension (`daemonVersion`) -> the `protocol_mismatch` response -> the host (relay) -> `onResponse` of the daemon -> the MCP result. And for the panel: the daemon hello -> the extension (S3, the compare) -> the panel.

**CC3, upgrade.** Claim: a second run of the install command gives the new version to the next session with no other step.
- Entry: version A is installed and a client session is live. The person runs the install command of version B (a gate release with the same protocol).
- Exit: the live session still works. A new client session shows `lba_version` B and `host_version` A. After a Chrome start, `host_version` is B. `lba doctor` prints no fault at each point. KS8 of INV-S repeats it with the release build (AM17).
- Broken looks like: the new daemon gets `no_browser`, or the registration file names a path that is gone.
- Hops: `install.sh` (the rename) -> the registration file (no change) -> the new daemon -> the old host -> Chrome start -> the new host.

**CC4, uninstall.** Claim: one command removes each LBA file that is not data of the person, and LBA does not come back.
- Entry: an install with an audit log, a pairing file, and a live Chrome with the extension. The person runs `lba uninstall` and answers "n". The minimal case: only the registration file exists.
- Exit: the registration file, the socket folder, and the pairing files are gone. `audit.jsonl` is there. After 60 seconds the socket folder is still gone, and the panel shows H1. A second run exits 0 with E4.
- Broken looks like: exit 0, and the host makes the socket folder again.
- Hops: `lba uninstall` (E1 to E5) -> the live host (ends) -> the worker (tries again, H1).

**CC5, tool ban.** Claim: a tool that a policy file bans cannot run, and the refusal names the source.
- Entry: a `policy.md` with `## Block tools` and `- navigate` (the user file on the host, and the organization file in the guest; AM15). The minimal case: the file holds only that section.
- Exit: the tool list of a new session has no `navigate`. A call of `navigate` returns `tool_blocked` with the source of the file (`user` or `organization`), the page server gets no request, and `browser_status` shows the count 1.
- Broken looks like: the tool is absent from the list, and a call by name still loads the page.
- Hops: the file -> `internal/policy` (the seventh section) -> the tool table -> the call check -> the result and the audit line.

**CC6, first run.** Claim: a person with one part absent learns the absent part from LBA itself.
- Entry (case (d) is AM63): (a) the program with no extension, a first tool call; (b) the extension with no registration file, the panel open; (c) no Chrome process. (d) A daemon whose read of `Local State` is refused (on a scratch Chrome: the sandbox profile `no-local-state` of #A18, which gives the same error as macOS), the pick of the panel open, and no pairing record.
- Exit: (a) `no_browser`, then `browser_launch` returns `extension_missing` with the S6 fix. (b) The panel shows H1 with the text of Chrome, and after `lba register` and one press of "Try again" it shows the normal panel with no Chrome start. (c) `browser_launch` starts Chrome. (d) The pick shows B9 with its reason and its step, and `browser_launch` returns `launch_failed` with the S20 fix.
- Broken looks like: (b) needs a Chrome start that no text names.
- Hops: the daemon texts -> the MCP result. And: `chrome.runtime.lastError` -> `host_error` -> the panel block -> "Try again" -> `connectNative`. And (d): `launch.ReadProfiles` (the permission error) -> `profiles_error` in the daemon hello -> the host (relay) -> the store of the extension -> the pick (B9); and `browser_launch` -> S20 -> the MCP result.

**CC7, no connection of its own.** Claim: a full LBA session needs no network access of the program.
- Entry: `lba`, started by a client and by Chrome under `sandbox-exec` with a profile that ends a process at each network operation except on Unix sockets (AM16). One session with `navigate` to a loopback page and `read_page`. The host row uses the `lbatest` build, and KS7 of INV-S the release build.
- Exit: each call passes, and no `lba` process ends. A control step shows that the profile ends a program that does connect.
- Broken looks like: an `lba` process that ends, or a call that fails only under the sandbox.
- Hops: the client -> `lba mcp` -> the socket -> `lba host` -> Chrome.

**CC8, the stranger.** Claim: a person with only the public documents installs LBA and completes T8.
- Entry: a new tart guest with Google Chrome, no repository, and the public quick start. A subagent types each command and makes each click through `uidrive`.
- Exit: at least 9 of the 10 T8 runs pass their check on the report of the page server, through Claude Code, and each task passes one time or more (AM26). A second subagent finds no step in the record that the documents do not give.
- Broken looks like: T8 passes, and the record has a step from outside the documents.
- Hops: the quick start -> `install.sh` -> the store item ("Add to Chrome") -> the client entry -> the first site prompt -> T8.

**CC9, `file_upload` on a store install** (`TBD-2`, D16). Claim: T14 passes with the store extension after one setting that the error names.
- Entry: the store extension with the switch off, then on.
- Exit: off gives `file_access_off` with the S16 fix. On, the page server logs the file with its SHA-256.
- Broken looks like: "Not allowed" from Chrome with no fix.
- Hops: the manifest -> the switch of Chrome -> `isAllowedFileSchemeAccess` -> `file_upload`.

### 7.4 Migration plan

Four things have a predecessor. Each moves in one issue, with its pins (research, CIC-19 to CIC-23).

| Predecessor | New | Call sites | Order |
|---|---|---|---|
| The version literals: `internal/daemon/mcp.go:13`, `extension/manifest.json:4`, `extension/package.json:3`, `extension/package-lock.json:3` and `:9` | `VERSION` and the stamp (S1) | The Makefile build line (`Makefile:16`) and its pin `cmd/lba/build_test.go:25`; `internal/daemon/mcp_lbatest_test.go:173` | Expand: add `VERSION` and the stamp. Migrate: the three files read it. Contract: the test of S1. |
| Both `protocol_mismatch` texts | S5 | `internal/daemon/version.go:15-18`; `extension/src/dispatch.ts:233-242`; `test/fakeext/fakeext.go:689-697`; the pins `extension/test/dispatch.test.ts:44-45` and `internal/daemon/version_lbatest_test.go:20-21`, `:26`; `docs/DEV_SETUP.md:479`; spec `:634`, `:854`; `schema/README.md:183`, `:201` | One issue, both sides and each pin. |
| The extension ID `agmbedgicndepfbaimjnlidgbflgijio` | The store ID (S11) | `internal/install` (the origin constant), `extension/manifest.json:7` (`key`), `docs/DEV_SETUP.md` (the `Extension ID:` line, which two tests read), `test/gate/scratch/extid_test.go:23`, and the M1 scripts and records that the research lists | One issue, after the person gives the ID and the key. The author then runs `lba register` one time. |
| `permissions: "site permissions (M2.2)"` | `"site permissions"` (S4) | `internal/daemon/tool_status.go:17`, the schema, the fixtures, the gate scripts, and the spec | The contract issue. |

`lba register`, `lba unregister`, `docs/DEV_SETUP.md`, and the "load unpacked" route stay. The new modes and the new documents are additions.

## 8. Phase 4: the design specs (approved 2026-11-30)

The mockups: [LBA M5 UI states](https://claude.ai/artifact/5PvzCQMv4JcL9a5DiHa1dy) (version 2, private; version 2 has the V2 text of AM30). Each frame is 360 px wide and uses only the rules of `extension/lba.css`. M5 adds no CSS rule. The only other surface of M5 is the terminal (S8, S9, S10, S13).

### 8.1 States

| Board | State | When | Owner issue |
|---|---|---|---|
| H | H1 Chrome cannot find the program | No client is live, and the fault text of Chrome says that the host is not found. | The panel issue |
| H | H2 The program does not accept this extension | The fault text says that access is forbidden. | The panel issue |
| H | H3 The program stopped | Each other fault text. | The panel issue |
| H | H4 A try runs | After a press of "Try again", until Chrome answers. | The panel issue |
| V | V1 The program is older | A daemon hello with a lower protocol. | The version issue |
| V | V2 The extension is older | A daemon hello with a higher protocol. | The version issue |
| V | V3 An update waits | Only if D14 gives a handler. | A defect issue of INV-S, part 2, if any (AM56) |
| B | B9 macOS refuses the profile list (D29, AM63) | The pick is open, the union of the profile lists is empty, and a live client has `profiles_error`. It replaces B8 ("LBA could not read the profile list.", M2.1 D49) for that case. | #A18 |

### 8.2 Spec blocks

**Block "LBA program" — H1, H2, H3, H4**

| Property | Value |
|---|---|
| Place | The first block of the status area, before the client blocks. It replaces the one `p` of `HOST_TEXT` (`extension/src/panel_view.ts:194`, `:218`). |
| Container | `.block` |
| Title | `h2`, "LBA program" |
| Reason | `p.error` |
| Step | `p`, then the command in `p.path` |
| Controls | `.buttons`: one `button` "Try again", then a link. In H4 the button is disabled and reads "Trying…". |
| Notes | Two `p.help` lines. H4 has only the first. |

Copy:
- H1 reason: "Chrome cannot find the LBA program." Step: "Install LBA with the command from the quick start. If LBA is installed, run this command in Terminal:" Command: `lba register`
- H2 reason: "The LBA program does not accept this extension." Step: "The registration is from another version of LBA. Run this command in Terminal:" Command: `lba register`
- H3 reason: "The LBA program stopped." Step: "Run this command in Terminal. It finds the fault and gives the fix:" Command: `lba doctor`
- Link: "Open the fault guide"
- Note 1: "Chrome says: <the text of `chrome.runtime.lastError`>"
- Note 2: "LBA tries again every 30 seconds."

Paths: from H1, H2, or H3, a press of "Try again" goes to H4. From H4, the answer of Chrome goes to H1, H2, H3, or the normal panel. "Open the fault guide" opens `docs/user/FAULTS.md` of the public repository in a new tab, at the part of the fault.

**Block "LBA program" — V1, V2**

| Property | Value |
|---|---|
| Place | The same block and place as board H. |
| Reason | `p.error` |
| Versions | `dl` with two rows: "Extension" and "Program", each with its release version |
| Step | `p`. V2 also has one `p.help` line and `p.path` with `chrome://extensions`. |
| Controls | `.buttons`: the link only |

Copy:
- V1 reason: "The LBA program is older than this extension." Step: "Run the LBA install command again. Then start your MCP client again."
- V2 reason: "This extension is older than the LBA program." Step: "Start Chrome again. Chrome then gets the new version of the extension." Help line: "To get it now, open the Extensions page, turn on \"Developer mode\", and press \"Update\"." (AM30)

**Block of the pick — B9 (D29, AM63)**

| Property | Value |
|---|---|
| Place | The pick block of M2.1 (`extension/src/browser_view.ts`, `showNoList`), in the place of B8. |
| Container | `.block` |
| Title | `h2`, "Pick the profile of this browser" (the title of B8 and of the form) |
| Reason | `p.error` |
| Step | `p`, then the settings path in `p.path` |
| Notes | One `p.help` line |
| Controls | `.buttons`: the button "Cancel" (as B8), then the link "Open the fault guide" |

Copy:
- Reason: "macOS does not let LBA read the profile list of Chrome."
- Step: "Give Full Disk Access to the app that starts your MCP client, for example Terminal:" Path: "System Settings > Privacy & Security > Full Disk Access"
- Help line: "Then quit that app, open it again, start the MCP client again, and pick again."
- Link: "Open the fault guide", to the part "macOS does not let LBA read the profile list" of `docs/user/FAULTS.md` (the anchor `b9` of `FAULT_ANCHORS`).

Paths: "Cancel" goes back to the block "This browser", as from B8. The link opens the fault guide in a new tab. A new client session with the grant sends a hello with a list, and the next pick shows the form.

**Block "Update" — V3 (conditional)**

Copy: "A new version of the LBA extension is ready. Chrome installs it when you start Chrome again." Then `p.help`: "The update ends a Stop and each answer \"for this session\"."

## 9. Milestones

| Milestone | Use cases | Exit |
|---|---|---|
| M-A, the program | UC1, UC4 to UC9, UC18, UC20, UC23, UC27 | INV is done. The contract, the version, the commands, the install script, the texts, the panel, and the package targets pass their G1 and G2 rows. |
| M-B, the documents and the review | UC3, UC10 to UC17, UC24, UC25 | Each document exists and matches the shipped build. The threat model is done, and each finding is fixed or recorded. G3, SIZE, and REL pass. |
| M-C, the release | UC2, UC19, UC22, UC26 | The public repository exists with the release (AM37), S1 passes, the store item is approved, both parts of INV-S are recorded, G51 and R51 are done, and S2 passes. |

## 10. Phase 5: the issues and the gate criteria (draft, 2026-11-30)

The issue bodies are in `docs/M5_ISSUE_DRAFTS.md`. One repository, `cleotev/browser_agent`. Each issue is assigned to the person. The issues use the form of `docs/M4_ISSUE_DRAFTS.md`. Gate steps replace stage issues, because LBA has no deploy lanes. M5 has no feature switch: each change is in the build or not.

### 10.1 Amendments from the drafting (2026-11-30)

| ID | Changes | Text |
|---|---|---|
| AM1 | D7, D14, D16, D25 | A draft store item cannot be installed. Only a published item can, and each publish needs a review. So the store rows of the investigation (the update timing, the file access switch, an install over an unpacked copy, what an uninstall removes) are the new gate step INV-S, after the first approval. The first submission (0.5.0) has no `activeTab`. If INV-S confirms research fact 6, version 0.5.1 adds `activeTab`, and that update is also the update that the timing row needs. If INV-S does not confirm it, a 0.5.1 with no manifest change gives the update. The order of D7 becomes: the code and the documents; the security review; the repository goes public with the release 0.5.0; S1; the store review of 0.5.0 (unlisted); INV-S and S2; then 0.5.1 and the run of CC9. M5 closes when S2 passes, INV-S is recorded, and CC9 passes or its limit is recorded. |
| AM2 | D24, D25 | A release build takes the home folder from the user record and not from `$HOME` (research TMS-13). So no gate row on the host runs `install.sh`, `lba register`, or `lba uninstall` of a release build: it would change the real account of the author. On the host, these rows use the `lbatest` build under `LBA_TEST_ROOT`. The release build runs them only in the tart guest (S1, S2). |
| AM3 | D25 | The quarantine row of the investigation runs in the tart guest. So no Gatekeeper dialog comes on the screen of the person. |
| AM4 | S11 | A second marker: `{{decision:store_public_key}}`, the public key that the dashboard shows for the draft item. The person gives both values after the draft upload. |
| AM5 | S13 | `install.sh` reads the base URL of the assets from `LBA_INSTALL_BASE`, with the GitHub release as the default. A gate serves a gate archive from the local test server through it, and a person can use a mirror. |
| AM6 | D19 | One fix from the research goes in the plan now: `lba host` refuses a first argument that is not the allowed origin (TMS-8). Each other finding of the investigation or of the threat model becomes a new issue through Phase 5.5 (the rule "Corrections re-enter the checks"). |

### 10.2 Issue list

Each issue but A0 also blocks on A0 (AM39). A0 waits for the start step of the person (section 10.3, START), which is outside the board.

| Draft | MS | Title | Use cases | Blocks on |
|---|---|---|---|---|
| A0 | M-A | Base check: `main` after the merge of `m4` against the facts of plan section 5 and the research notes | all | the start step of the person (AM39) |
| A1 | M-A | The M5 contract: spec 17.6, the schema, the codecs, the fixtures, `protocol_version` 5, `lba_version` in each hello, the forward rule, the `browser_status` keys, and the codes `tool_blocked` and `file_access_off` | UC4, UC6, UC19, UC20 | — |
| A2 | M-A | Test bed: the rows folder `test/acceptance/m5/rows`, the targets, the record form, the gate archive, and the asset route of the test server | infrastructure for UC1 to UC27 | A1 |
| A3 | M-A | Investigation: the rows K1 to K14 (gate step INV) | infrastructure for UC1, UC4, UC7, UC9, UC12, UC16, UC23 | A2 |
| A4 | M-B | Intake: the M5 scope from the M3 findings and the M4 build, the client entries, and the T8 tools | UC3, UC15, UC16, UC17, UC22 | A0 (waits for #425, #370, #369) |
| A5 | M-A | Version and release build: `VERSION`, the stamp, `lba version`, `make release`, and the changelog | UC8 | A1 |
| A6 | M-A | Version skew: the two `protocol_mismatch` texts, `host_version`, and the panel states V1 and V2 | UC6 | A1, A2, A5, A7 |
| A7 | M-A | First run: the panel block "LBA program" (board H), "Try again", and the fix of `extension_missing` | UC4 | A1, A3 |
| A8 | M-A | `lba doctor`: the checks and their fixes | UC5, UC23 | A2, A3, A5, A18 |
| A9 | M-A | `lba uninstall`: the order, the question about the logs, and the live daemon check | UC9 | A2, A3, A5, A13 |
| A10 | M-A | `install.sh`, its gate copies, and the Chrome warning of `lba register` | UC1, UC5, UC7 | A2, A3, A5, A8 |
| A11 | M-A | Store package: `make package`, the two zips, the icons, the notices in each artifact, the notice tests, and the public suffix list | UC2, UC18, UC25 | A5, A10 |
| A12 | M-A | `## Block tools` in `policy.md` and the code `tool_blocked` | UC20 | A1, A2 |
| A13 | M-A | The audit log cap of 50 MiB | UC27 | A2 |
| A14 | M-A | No connection of its own: the two source tests, the `sandbox-exec` row, and `connect-src` | UC12 | A2, A3 |
| A15 | M-A | `lba host` refuses an origin that is not the allowed origin | UC16 | A3 |
| A16 | M-A | The store ID and key: `allowed_origins`, the manifest `key`, and each pin of the old ID | UC2 | A1, and the two values of the person |
| A17 | M-A | `file_access_off`: `file_upload` checks the file access of the extension | UC19 | A1, A2 |
| A18 | M-A | The profile list: a refused read of `Local State` names Full Disk Access (#465, D29) | UC4, and infrastructure for UC23 | A1, A6, A14 |
| CC1 | M-A | Chain: install | UC1, UC2, UC23 | A6, A7, A8, A10, A11, A16 |
| CC2 | M-A | Chain: version skew | UC6 | A6 |
| CC3 | M-A | Chain: upgrade | UC7 | A6, A10 |
| CC4 | M-A | Chain: uninstall | UC9 | A7, A9 |
| CC5 | M-A | Chain: tool ban | UC20 | A12 |
| CC6 | M-A | Chain: first run | UC4 | A7, A18 |
| CC7 | M-A | Chain: no connection of its own | UC12 | A14 |
| B1 | M-B | Documents: the quick start (`README.md`) and the support list | UC3, UC14 | A4, A8, A10, A16, A18 |
| B2 | M-B | Documents: the fault guide and the uninstall guide | UC10, UC11 | A6, A7, A8, A9, A10, A18 |
| B3 | M-B | Documents: the privacy statement and the limits page | UC12, UC13, UC26 | A4, A13, A14 |
| B4 | M-B | Documents: the user guide and the reference, with the reference test | UC15, UC24 | A4, A12, A17 |
| B5 | M-B | The threat model: `docs/user/SECURITY.md` and the three spec texts | UC16 | A3, A4, A14, A15 |
| B6 | M-B | Store listing: the texts, the permission reasons, the data answers, the test instructions, the icon, and the screenshot | UC17 | A11, A16, B1, B3 |
| CC8 | M-C | Chain: the stranger (the recipe, the guest, and the judge form for S1 and S2) | UC22 | A4, A10, A11, B1, B2, B6 |
| C1 | M-C | The store rows: the script of gate step INV-S | UC19, UC26 | A2, A11, A14 |
| C2 | M-C | Version 0.5.1: `activeTab` if INV-S confirms that the file access switch needs it, and the corrections from the INV-S record | UC19, and infrastructure for UC26 | A17, C1, and part 1 of INV-S |
| CC9 | M-C | Chain: `file_upload` on a store install | UC19 | A17, C2 |
| B7 | M-B | The spec, the docs, the test READMEs, and the link test of the user documents | UC25 | each issue of M-A and M-B, CC8, and C1 |

CC4 is the lifecycle issue of Check 6 for the install state (section 7.2). A4 can add issues to the board. Each new issue goes through Phase 5.5 and a new version of the sign-off page before it starts.

Proposed (#483, 2026-12-07): no new row. The intake A4 proposes no new issue and no draft `N1` (section 4.3). It proposes changes of the drafts A17, B1, B2, B3, B4, CC8, and B7 (#496, #505, #506, #507, #508, #511, and #515), and the person approved each on 2026-12-07 (section 4.7): the drafts and the bodies of these seven issues have the changes.

### 10.3 Gate steps

| Step | Command | What it runs | Who | Time (estimate) | On a failure |
|---|---|---|---|---|---|
| START | `git merge origin/main` on `m5`, `git push`, then `/project-orc 15` with the base `m5` | The start of the board (AM39). After `m4` is in `main`, `m5` gets the merged `main`, so that `project/15` is cut from a tree with the M3 and the M4 code. | The person | 10 minutes. Window: after `m3` and `m4` are in `main`. | #A0 halts when `origin/main` is not an ancestor of the work branch. |
| INV | `make investigate-m5` | The rows K1 to K14 (D25, AM1, AM3, AM14, AM63): the host through a linked path, a registration with no Chrome start, the four first-call cases, the text of Chrome for each host fault, the quarantine attribute (in the guest), `sandbox-exec`, `connect-src`, the removal of the socket folder under a live host, the two same-user paths, the storage files, a registration before the first run of Chrome, the extension in the profile files and the Chrome version, the arguments that Chrome gives the host, and (K14, in the guest) the read of `Local State` and the write of the registration file with no Full Disk Access. | The agent of A3 | About 100 minutes (not measured). Cost: the usage of the agent, no model call through LBA, and one guest place for K5 and K14. Window: the computer idle and unlocked, one live run at a time. | A failed row files a defect, and its fallback applies. |
| G1 | `make acceptance-m5` | Each `g1` row of `test/acceptance/m5/rows/`: the rows of each issue and of CC1, CC2, CC5, CC6, and CC7. Scratch Chromes, with the `lbatest` build (AM2). The row `CC9-switch` has its run of record in G51. | A gate subagent | About 60 minutes | The issue that owns the row repairs it. One rerun for a reason of the harness. |
| G2 | `make acceptance-m5-lifecycle` | Each `g2` row: CC3 and CC4 (an upgrade and an uninstall under a live host). | A gate subagent, after G1 | About 15 minutes | As G1 |
| IMG | the subagent reads the images | The images of the panel states H1, H2, H3, V1, and V2 (AM21), the image `cc4-h1` of CC4, the image `b9` of A18, and the image `store-panel` of B6. | A second subagent, after G1 and after G2 | 10 minutes | `no` fails the row. `unclear` goes to the person. |
| G3 | The M1, M2.1, M2.2, and M4 gate targets, and the M3 rows (`make acceptance-m3-rows`) | The earlier gates on the M5 code that need no model (D27) | A gate subagent | About 2 hours | One rerun of a target for a reason of the harness. A row that fails for an M5 change: the owner issue repairs it. |
| SIZE | `make toolsize` | Each tool list of M4. M5 adds no tool. | A gate subagent. No Chrome. | 1 minute | A list at 3,000 tokens or more fails. |
| REL | `make vulncheck`; `make public-tree PUBLIC_DIR=<dir>`; then, in the public tree, `make test`, and `make release` and `make package`, each two times from a clean clone of that tree | AM37 and AM43. `govulncheck` on the release commit (it sends module names to `vuln.go.dev`). The public tree as one local commit with the local tag `v<VERSION>`, with no private path and no home path of the author. The tests pass in the public tree. The same bytes two times, no `lbatest` tag (`go version -m`), `lba version`, the files of each archive, and the notices. | A gate subagent. No Chrome. | 30 minutes | A5 or A11 repairs it. A vulnerability that the program reaches goes to the person. |
| PUB | The part "PUB" of `docs/RELEASE.md` | AM37 and AM38. The person gives the present repository the name `browser_agent-dev` (it stays private), makes the new public repository `browser_agent` with no content, turns on private vulnerability reports, and sets the description. On the word of the person, a subagent pushes `main` and the tag from the public tree of REL, runs `make check-addresses`, makes the GitHub release with the assets of S12, compares the SHA-256 of each published asset with the REL record, and changes the links in the open issue bodies of the board to `browser_agent-dev`. | The person (the two repositories and the settings). A subagent for each other step. | 30 minutes. Window: after G1, G2, IMG, G3, SIZE, REL, B5 (the security review), and B7 pass, and each finding that the person marks "before the release" is closed. | A 404 from `make check-addresses` stops the step before the release is made. A document commit repairs it (AM48). |
| S1 | `test/acceptance/m5/STRANGER.md`, parts 1 to 4, then the check command of part 4 and the judge of part 7 | The stranger test in a new tart guest: `install.sh` from the public release, the extension by "load unpacked" from the release zip, Claude Code, and T8. The documents come from the public `main` at a recorded commit, and the assets from the tag (AM48). | A gate subagent, and a second subagent as the judge. The person puts a model credential in the guest. | About 90 minutes. Cost: Claude Code usage for 5 tasks, 2 runs each. Window: after PUB, with the computer idle and unlocked, one live run at a time. | A step from outside the documents fails the step. The document issue repairs it, and a document commit puts the repair on the public `main` (AM48). One rerun. |
| STORE | The dashboard, with the texts of B6 | A gate subagent makes the screen recording of AM41 on a scratch Chrome, with the script of `docs/store/LISTING.md`. The person puts it on a video site, confirms the license reading of AM44, and then submits version 0.5.0 as an unlisted item, with deferred publish, and publishes it after the approval. | The person, and a gate subagent for the recording | The review: days to weeks. Cost: the registration fee, and Claude Code usage for one task (the recording). Window: after PUB. A deferred publish ends 30 days after the approval. | A refusal goes to the person (D7). |
| INV-S, part 1 | `test/acceptance/m5/store/INV-S.md`, with `bash test/acceptance/m5/store/inv-s.sh stage <dir>` | The store rows KS1 to KS4, KS6, and KS7 on the published item 0.5.0, in a tart guest with the release build: the install dialog, the file access switch, an install over an unpacked copy, what an uninstall removes, a tool ban from an organization file that root owns (AM15), and a session under `sandbox-exec` (AM16). | A gate subagent | About 60 minutes. Cost: the usage of the gate subagent, no model call through LBA, and one guest place. Window: after the store publishes 0.5.0, with the computer idle and unlocked, the internet in the guest, and one live run at a time. | A row that differs from the plan goes to the person with the facts. |
| G51 | The steps G1, G2, IMG, G3, SIZE, and REL again, on the release commit of version 0.5.1, which has #C2 and #CC9 | The gate pass of version 0.5.1 (AM59), with the row `CC9-switch` of #CC9. A manifest with a new permission does not go to the store with no gate run. | A gate subagent, and a second one for IMG | About 3.5 hours. Window: after #C2 and #CC9 merge. | As each step |
| R51 | The part "Release 0.5.1" of `docs/RELEASE.md`, which #C2 writes | The public commit and the tag `v0.5.1`, `make check-addresses`, the release, the compare of each published asset with the REL record of G51, and the store submission of version 0.5.1 (AM18). | The person submits. A subagent does each other step on the word of the person. | 30 minutes, then the review: days to weeks. Window: after G51. | A refusal goes to the person. |
| S2 | `test/acceptance/m5/STRANGER.md`, part 5 (a new guest, and the parts 1 to 4 again with the store route), then the judge of part 7 | The stranger test with the store item: `install.sh`, "Add to Chrome" by a real click, Claude Code, T8, and then the uninstall guide, with `lba uninstall` on a terminal (AM58). The documents come from the public `main`, which has the store route after R51 (AM47). | As S1 | About 90 minutes. Cost: as S1. Window: after R51 and with the store item published (0.5.0 or 0.5.1; the record names the version), with the computer idle and unlocked, one live run at a time. | As S1 |
| INV-S, part 2 | `test/acceptance/m5/store/INV-S.md`, and `test/acceptance/m5/store/CC9.md` with `cc9-off.json` and `cc9-on.json` | In the guest of part 1, which still has 0.5.0: the timing of the update to 0.5.1 (KS5), a second run of the install command (KS8, the release proof of CC3), and the store run of CC9. | A gate subagent | About 60 minutes. Cost and window as part 1, after the store publishes 0.5.1. | A record of KS5 or KS8 that differs from a user document becomes a defect issue of the gate (AM56). |

M5 closes when S2 passes, both parts of INV-S are recorded, and CC9 passes or its limit is recorded (AM1).

`GATE_DRY_RUN=1` with each `make` target starts no Chrome. Each step run has a new, empty `LBA_GATE_OUT` (`~/lba-gate-evidence/m5/<step>-<UTC>/`).

### 10.4 Gate criteria (draft)

The source is spec section 14 and the registry. M5 has no test of spec section 10 of its own.

| ID | Criterion | Kind | Proved by | Status | Evidence | Date |
|---|---|---|---|---|---|---|
| UC1 | One command installs `lba` and writes the native messaging file. | T | A10, CC1, G1, S1 | open | | |
| UC2 | The store extension connects to the installed program with no step by hand. | A | A11, A16, CC1, S2 | open | | |
| UC3 | The quick start gives a working entry for Claude Code, for Hermes, and for another client. | A | A4, B1, S1 | open | | |
| UC4 | With one part absent, the `fix` or the panel names the absent part, and "Try again" connects with no Chrome start. | T | A7, A18, CC6, G1, IMG | open | | |
| UC5 | The install stops with a message on a wrong platform, an old macOS, and with no Google Chrome. | T | A8, A10, G1 | open | | |
| UC6 | With different protocols, each call and the panel name both versions, the older side, and the step. | T | A1, A6, CC2, G1, IMG | open | | |
| UC7 | A second run of the install command gives the new version to the next session. | T | A10, CC3, G2, INV-S | open | | |
| UC8 | A release has one version, `lba version`, a tag, a changelog, the same bytes from two builds, and no test hook. | T | A5, REL | open | | |
| UC9 | `lba uninstall` removes each LBA file that is not data of the person, asks about the logs, and LBA does not come back. | T | A9, CC4, G2, IMG, S2 | open | | |
| UC10 | The uninstall guide removes each other trace. | A | B2, S2 | open | | |
| UC11 | The fault guide has each fault of the registry, and each panel link goes to its part. | UC | B2 | open | | |
| UC12 | The program and the extension open no network connection of their own, and the privacy statement says what LBA stores. | T | A14, CC7, B3, G1, INV-S | open | | |
| UC13 | The limits page states each limit of the registry. | UC | B3 | open | | |
| UC14 | The support list names the tested and the minimum versions. | UC | B1 | open | | |
| UC15 | The reference has each tool, each config key, and each error code of the build, and a test fails when one is absent. | T | B4 | open | | |
| UC16 | The threat model covers the three attackers, and each finding is fixed or recorded. | UC | A3, A15, B5 | open | | |
| UC17 | The store item has each text and each asset that the dashboard asks for, and the review approves it. | A | B6, G1, IMG, STORE | open | | |
| UC18 | Each shipped artifact holds `LICENSE` and `NOTICE`, and the notice tests cover the Go version, the key tables, and each license text. | T | A11, REL | open | | |
| UC19 | With the store extension, `file_upload` works after one setting that the error names, or the limit is recorded. | A | A17, C1, C2, CC9, G1, G51, INV-S | open | | |
| UC20 | A banned tool leaves the list, a call returns `tool_blocked` with its source, and no page loads. | T | A12, CC5, G1, INV-S | open | | |
| UC22 | A clean guest with only the public documents installs LBA, and at least 9 of the 10 T8 runs pass, with each task passed one time or more. | A | CC8, S1, S2 | open | | |
| UC23 | `lba doctor` finds each fault of its list and prints the fix. | T | A8, CC1, G1 | open | | |
| UC24 | The user guide explains each safety feature. | UC | B4 | open | | |
| UC25 | The snapshot is new in the published build, and the spec and the docs say what M5 built. | UC | A11, B7 | open | | |
| UC26 | An update of the extension has a recorded timing, and the limits page or a handler covers it. | A | C1, B3, INV-S | open | | |
| UC27 | A daemon start renames an audit log over 50 MiB, and one old file stays. | T | A13, G1 | open | | |
| EARLIER | The earlier gate targets pass on the M5 code, and each tool list stays under 3,000 tokens. | T | G3, SIZE, G51 | open | | |

Proposed (#483, 2026-12-07): no new row. The intake proposes no new use case and no new gate criterion (section 4.6). The person approved Q4 and Q5 of section 4.6 on 2026-12-07 (section 4.7): the new lines of the documents are parts of UC10, UC12, and UC13, and the criteria of these rows do not change.

### 10.5 Amendments from the join of the drafts (2026-11-30)

The six drafting agents gave 94 notes, and some more after the revision round (AM29 to AM36; there is no AM33). Each ruling below is the choice of the planner. The person sees the list at the Phase 5.5 gate.

| ID | Changes | Text |
|---|---|---|
| AM7 | S12, S14 | Two zips. `lba-extension-<VERSION>.zip` is a release asset and the "load unpacked" route: its manifest keeps `key`, so the unpacked copy has the store ID. `lba-store-<VERSION>.zip` is the store upload: no `key`, and not a release asset. `make package` makes both. #A11 owns both. |
| AM8 | S13, section 8 | `install.sh` changes no shell file. When `~/.local/bin` is not on the PATH, it prints the one line that adds it for zsh, and the quick start has that line as a step. The panel copy keeps `lba register` and `lba doctor`. Each part of the fault guide also gives the form with the full path. |
| AM9 | S5 | The order of the sides in the message is fixed and the same on both sides: the extension, then the host, then the daemon. Example: `version mismatch: the extension 0.6.0 (protocol 6), the daemon 0.5.0 (protocol 5)`. |
| AM10 | S15 | Two count keys: `user_policy_tools` and `organization_policy_tools`. A tool item does not count in `user_policy_rules` or `organization_policy_rules`. A drop of the lists of a file (`too_large`) does not drop its tool bans, because a ban does not travel in the hello. |
| AM11 | S16 | `file_access_off` has the message "the LBA extension has no access to file URLs" and the source `builtin`. |
| AM12 | S1, S4 | The version is the Go variable `Release` of the new package `internal/version`, with the default `0.5.0`. #A1 makes it and reads it for `lba_version`. #A5 adds `VERSION` and the stamp. #A1 adds `host_version` with the value `null`, and #A6 fills it from the host hello. |
| AM13 | S3 | The Go decode already ignores an unknown field. The gap is a known field with another JSON type, which makes the decode fail and drops the hello. So the daemon reads the version fields of a hello with `proto.PeekHello` before the full decode. The extension needs only the read of `lba_version`. |
| AM14 | 10.2 | New blocks: #A6 on #A2 and #A7 (one panel file, `program_view.ts`); #A8 on #A2 and #A3; #A9 on #A3, #A5, and #A13; #A11 on #A10. #A2 owns: a scratch Chrome with no registration file, the two skew builds (`lba-next`, `ext-next`), the gate archives 0.5.0 and 0.5.1, and the asset route with a wrong checksum. #A5 owns the help text of S7, and #A8 and #A9 each add a line. #A13 adds `paths.AuditOldPath`. #A10 copies `install.sh` into the gate folder. #A14 adds the row field `sandbox`. The investigation gets two rows: K12 (the extension in the profile files, and the Chrome version from `Info.plist`) and K13 (the arguments that Chrome gives the host). |
| AM15 | CC5 | On the host an organization file is never accepted (spec 17.4, Policy files, item 12). So the host rows of CC5 use the user file and the source `user`. The source `organization` has the unit test of #A12 and the row KS6 of INV-S, in the guest, with a file that root owns. The Entry of CC5 reads "a `policy.md`". |
| AM16 | CC7, D17 | A plain deny rule of `sandbox-exec` writes no line that `log show` finds (a try of 2026-11-30). So the profile ends a process at a denied network operation, and a control step shows that it ends a program that does connect. The Exit of CC7 reads: "each call passes, and no `lba` process ends". The host row uses the `lbatest` build (AM2), and KS7 of INV-S runs the release build under the same profile in the guest. If K6 fails, the two source tests prove UC12 alone, and the limit is recorded. |
| AM17 | CC3 | KS8 of INV-S, part 2, runs the install command a second time in the guest with version 0.5.1. It is the release proof of CC3. |
| AM18 | AM1, C2 | Version 0.5.1 is made in each case. #C2 sets `VERSION` to 0.5.1 with `activeTab` (path 1) or with no manifest change (path 2). The new gate step R51 releases it. INV-S has two parts around it. |
| AM19 | B7, A11 | The public suffix list refresh moves to #A11, so the published build has the new snapshot. #B7 lands before PUB, so the public repository has true documents. The records of S1, STORE, INV-S, R51, and S2 go in `test/acceptance/M5.md` by each gate step. #B7 also owns one test of each relative link of `README.md` and `docs/user/*.md`, and the dated decision at spec `:504` (D18). |
| AM20 | UC27 | Two daemons that are live for a long time can make the two files larger than 100 MiB together, because a live daemon writes to `audit.jsonl.1` with no check. This is a recorded limit. |
| AM21 | section 8, IMG | A press of "Try again" shows H4 until Chrome reports a fault, or until the port stays open for 2 seconds (`TRY_WAIT_MS`). H4 has its render test and no image in IMG. |
| AM22 | E1, E4, E5 | If K8 shows that a plain removal of an empty socket folder does not end the host, step 3 of E1 is a rename, one write, and a removal. A second `lba uninstall` asks no question, prints one line about kept logs, and removes them with `--remove-logs`. The command also removes `pairing-*.tmp`. The lines of E5 also say that a client entry that stays makes the two folders again at the next client start. |
| AM23 | AM6, A15 | #A15 has no `size:trivial` label: `test/fakeext` starts `lba` with its own origin. Until K13 records the argument, the check accepts the origin with and with no slash at the end. The word `host` still starts host mode (S7), so a same-user program can pass the check. #B5 records this limit. |
| AM24 | S11, 7.4 | `test/acceptance/M1.md` and the M2.1 sample log keep the old ID, because they are records of past runs. After #A16, the author runs `lba register`, loads the unpacked copy again, and pairs the browser again. |
| AM25 | S16 | Chrome can load the extension again when the file access switch changes (from general knowledge). The gate row of #A17 and KS2 record it. If it is true, the limits page says that the switch ends the session state. |
| AM26 | CC8 | The stranger test does not use `clientrun`, which needs a scratch Chrome. It runs `claude -p` on the client entry that the quick start made, and it checks the server report through ten `gaterun` rows with no Chrome. The pass bar is the bar of the spec (90 percent): 9 of 10 runs, and each task one time or more. |
| AM27 | B5, B6, A11 | #A11 adds a simple icon set (16, 48, and 128 pixels) for the `icons` key and the store, because `icon128.png` is the handover sign. The person can replace it before STORE. The store answer on remote code is "Yes", because `eval_js` runs a script of the client through the debugger. The contact for a security report is the private vulnerability report of GitHub, which the person turns on at PUB, and a root `SECURITY.md` points to it and to `docs/user/SECURITY.md`. A finding of #B5 is a new issue with the draft name `F<n>`. #C2 corrects each statement of #B2 and #B3 that the INV-S record changes. A test of #A10 ties the minimum macOS of `install.sh` to the Go value of #A8. |
| AM28 | 10.2 | A link issue and its chain issue can each have a row with the same entry, as in M4. Both stay. |
| AM29 | D11 | The release order for a new protocol version. A review takes days or weeks, so "`lba` first" would break each new install in that time. The order is: (1) the new `lba` is a GitHub pre-release, which `install.sh` does not take; (2) the extension goes to review with deferred publish; (3) after the approval, the person publishes the extension and marks the release as the latest in the same minute. `docs/RELEASE.md` of #A5 has the steps. Versions 0.5.0 and 0.5.1 have the same protocol, so M5 itself does not need it. |
| AM30 | S5, section 8 | The "Update" button of the Extensions page shows only with "Developer mode" on (from general knowledge). So the fix of an older extension is "Ask the user to quit Chrome and to start it again, so that Chrome updates the LBA extension.", and the V2 step is "Start Chrome again. Chrome then gets the new version of the extension.", with the "Update" button as a help line. KS5 of INV-S records if a Chrome start gets the update. |
| AM31 | AM27, B1 | The `README.md` of version 0.5.0 says that the store item is in review, and it gives the "load unpacked" route. #C2 adds the link of the store item in 0.5.1. #C2 also corrects each text of #B1 and #B6 that KS1 changes (the install dialog), and each statement that KS5 or KS8 changes. |
| AM32 | 10.2 | #A5 owns the folder `release/`, the target `release-archive`, and the checksum form. The store zip is in `release/store/`. #A10 has the new title "`install.sh`, its gate copies, and the Chrome warning of `lba register`", and it blocks on #A8, because its test reads `doctor.MinMacOS`. #C1 blocks on #A14, because KS7 uses its sandbox profile. |
| AM34 | D25, AM3 | Row K5 has no silent fallback. If `curl` sets the quarantine attribute in the guest, or the program does not run there, #A3 halts for the person. `install.sh` never removes the attribute by itself, because that step goes around Gatekeeper (spec section 14, item 3). |
| AM35 | D17 | If `connect-src 'none'` breaks only the tap copy of the gate extension, the manifest gets it, and the tap copy removes it, as it already adds its own host permission. |
| AM36 | S14 | The `icons` key also changes the toolbar icon. #A11 says so, and gate step G3 proves that the badge of T18 still shows. |

## 11. Phase 5.5: the second-pass review (2026-11-30)

`docs/M5_REVIEW_NOTES.md` has the 63 findings that stayed after the refutation (run `wf_f64f91d3-1d7`, eleven checks). Six have the severity `blocker`, which are four different faults. Check 9 (library edges) does not apply: one repository. The wire traces (F8), the scored checklist (F18), and the state matrix (F46) go in the epic in Phase 6.

### 11.1 Rulings of the person (2026-11-30)

On 2026-11-30 the person read the eight questions with their recommendations and answered "yes". So each recommendation below is the ruling. Section 11.3 has the full text of each one (AM37 to AM44). The same "yes" lets the planner apply each ruling of sections 11.1 and 11.2 to the drafts. It is not the word to post.

| ID | Findings | Question | Recommendation of the planner |
|---|---|---|---|
| P1 | F9, F37 (blocker) | What becomes public at PUB. The repository has 196 remote branches, about 434 issues and pull requests, four author addresses in the commits, `research/` (tools that read strings of the `claude` program), `prototypes/`, and plan files with `/Users/cleo` paths. A public repository shows all of them, and the step has no way back. | Publish from a new repository with a clean history. The present repository gets the name `browser_agent-dev` and stays private. A new public repository `browser_agent` gets one commit for each release, made from the release tree with no `research/`, no `prototypes/`, and no plan or research documents. The Go module path and each address in the drafts stay the same. The alternative is the present repository, after a check list of the person. |
| P2 | F3, F10, F30 (blocker), F38 (blocker) | The panel link, the privacy policy address, and the quick start address name the branch `main`, and no step puts the M5 files on `main` before the release. | With P1: the public `main` is the release tree, so each address works. Without P1: the person merges `m5` into `main` before PUB and again before R51. In both cases, PUB and R51 read each fixed address with `curl -fsI` and fail on a 404. |
| P3 | F59 (blocker) | `project-orc` cuts `project/15` from `m5` one time. If `m5` is older than the merged `main`, each M5 issue works on a tree with no M3 and no M4 code. | The start of the board is a step of the person: after `m4` is in `main`, merge `origin/main` into `m5`, push, and then run `/project-orc 15` with the base `m5`. #A0 only checks the tree, and #A4 also blocks on #A0. |
| P4 | F2 | The forward rule covers a hello only. A response of a later build with a changed field type still gives a parse error and `no_browser`. | One general rule in place of the hello rule: when a line does not decode and its `v` is not the version of this build, the link gets the mismatch mark. |
| P5 | F42 | The store reviewer has no model account, and maybe no Apple silicon Mac. An item that "does not work" is refused. | The test instructions say what the reviewer sees with no program (state H1 with its text) and with the program and no client (the normal panel), and the listing gets a short screen recording of a real session. No new program feature. |
| P6 | F45 | If the person refuses `activeTab`, `file_access_off` names a switch that Chrome does not show. | Decide with the `activeTab` ruling after INV-S. In that case the fix becomes "Ask the user. `file_upload` needs the LBA extension from the release zip.", and the user guide names `## Block tools` with `- file_upload`. |
| P7 | F14 | No step checks the dependencies for known vulnerabilities. | Gate step REL runs `govulncheck` on the release commit. The run sends module names to `vuln.go.dev` from the computer of the author. |
| P8 | F17, item 6 | Nobody ruled on the license reading for a store package (MPL-2.0 section 3.2 for the suffix list, Apache-2.0 section 4). | The person confirms the reading, or names a reader, before STORE. The planner is not a lawyer. The notices and the public source of the data file are in place. |

### 11.2 Rulings of the planner

| Group | Findings | Ruling |
|---|---|---|
| The CC2 rows | F1, F20, F47, F53 (blocker), F55, F2 parts a and b | The hops of CC2 have two paths: the hello path (the daemon was live before the port opened) and the response path (the daemon started later). `CC2-lba-newer` registers `lba-next` as the host, so that the extension writes the expected text. The present setup stays as a third row with the true text (the host is older, "quit Chrome"). `CC2-ext-newer` starts the client first, so that the hello with the unknown field reaches an open socket. One row keeps the other order as the proof of the response path. |
| The CC5 rows | F19, F51 (blocker), F54 | An audit `end` line has `source` only for a prompt. The rows check the code on the audit line and the source on the MCP result. |
| Amendments that no draft has | F5, F12, F26, F34, F43, F48 | #A5 writes the order of AM29 in `docs/RELEASE.md`. #B1, #B6, and #C2 take AM31. Each draft cites the amendments that it applies. |
| Addresses | F4, F41 | The README gets the zip from the tag address (`releases/download/v<VERSION>/...`), and a test ties it to `VERSION`. |
| The PATH line | F28, F35, F57 | One file in each text: `~/.zprofile`, which a login shell reads with and with no terminal. |
| The draft upload | F6 | The plan and the epic get the steps of the person for the draft upload: what to zip, and where the dashboard shows the ID and the public key. |
| The investigation | F7 | Case 3 of K4 gets its own class. |
| Tags and the stranger test | F11, F62 | A pushed tag never moves, and a published asset is never replaced. The stranger test reads `README.md` and `docs/user/` from `main` at a recorded commit, and the assets from the tag. `main` never names a version with no release. The command cells of S1 and S2 name the file and its parts. |
| Withdraw and go back | F13 | `docs/RELEASE.md` gets a part "Withdraw a release". The README gives the install command of one given version. |
| The unpacked route | F15, F40 | The README has the upgrade steps of the zip copy and tells its users to move to the store item. The fault guide says that a zip copy does not update. The uninstall guide names the folder and the zip. |
| Help, reports, and notice of a new version | F16, F31, F32, F33, F36 | The README gets "Get help or report a fault". A fault form in `.github/ISSUE_TEMPLATE` asks for the output of `lba doctor` and `lba version`, and the guide warns that this output names the account and the Chrome profiles. `lba uninstall` and `lba doctor` print the full address of their guide. The README says that LBA never looks for a new version and how to learn of one. `docs/RELEASE.md` gets "After a release" (the download counts, the store counts, the reports). PUB corrects the description of the repository. |
| Deferred items | F17, F44 | Section 2.8 gets: a host and daemon log file, a format version for stored state (spec 17.6 says that a file with no version field is format 1), a signed tag and an SBOM, a sign of a newer `lba`, contributor documents, Chrome Beta and Canary and Chromium, and a gate run for each new Chrome version. |
| Names between drafts | F21, F22, F24, F25, F27, F29, F56, F58 | #A5 owns `TestMakeReleaseArchive`. #A8 and #A9 put their own texts in spec 17.6. #C2 has the rows for KS1 and KS7 and writes the 0.5.1 steps of `docs/RELEASE.md`. #B1 blocks on #A16, and #CC1 on #A6 and #A7. Each hop owner has a `## Chain` block. |
| Statements that wait for a gate | F23, F52 | A user document states a fact with its source and has no words "not tested". The gate record has the proof. A record of KS5 or KS8 that differs becomes a defect issue of the gate (`found-by:UC26` or `found-by:UC7`). |
| A banned tool in a fix text | F39 | #A12 sets the launch rule to false when `browser_launch` is banned. The limits page and the user guide say that a fix text of the extension can still name a banned tool. |
| Uninstall details | F49, F50 | S2 gives `lba uninstall` a terminal through `expect` and answers "y". #A9 removes the files of a stopped run also when nothing else stays. |
| The gate table | F60, F61, F63 | INV-S names its cost and its commands. A new gate step G51 runs `make acceptance-m5` and REL on the code of #C2 before R51, and it has the row of CC9. UC7 and UC12 also name INV-S. |
| For the epic | F8, F18, F46 | The wire traces, the scored checklist, and the state matrix go in the epic. |

### 11.3 Amendments from the review (2026-11-30)

Each amendment below is a ruling of section 11.1 or 11.2 in full. The first text of a decision stays in its table. Read a decision with its amendments.

| ID | Changes | Findings | Text |
|---|---|---|---|
| AM37 | D6, D7, D23, PUB, REL | P1; F9, F37 | **The public repository is a new repository.** The present repository gets the name `cleotev/browser_agent-dev` and stays private, with its history, its branches, its issues, and the boards. The new public repository `cleotev/browser_agent` gets one commit for each release, so the Go module path and each address stay. The private paths are in the new file `release/private.txt`: `research/`, `prototypes/`, `SPEC_SUMMARY.html`, and each plan, draft, research, and review document of `docs/` (`docs/M*_PROJECT_PLAN.md`, `docs/M*_ISSUE_DRAFTS.md`, `docs/M*_RESEARCH_NOTES.md`, `docs/M*_REVIEW_NOTES.md`, `docs/M*_CONTRACT_APPENDIX.md`). The new target `make public-tree PUBLIC_DIR=<dir>` writes the tracked files of `HEAD` with no private path into `<dir>`. `TestPublicTree` fails when the tree has a private path, or a file with the home path of the author, or when a tracked path of `docs/` is in neither list of the test. Gate step REL makes the tree, makes one local commit `LBA <VERSION>` with the public author identity that the person gives, sets the local tag, and runs `make test`, `make release`, and `make package` in that tree. So `lba version` prints the public commit. PUB pushes that commit and that tag. #A5 owns the file, the target, the test, and the parts "The public tree" and "PUB" of `docs/RELEASE.md`. Recorded limits: the spec and `CLAUDE.md` are public and name plan documents and issue numbers that the public repository does not have; and after PUB, GitHub no longer sends the old address to the private repository, so PUB changes the links in the open issue bodies of the board and the person changes the remote of each local clone. All M5 work after PUB continues on `m5` in `browser_agent-dev`. |
| AM38 | D23, PUB, R51 | P2; F3, F10, F30, F38 | **The fixed addresses.** The public `main` is the release tree, so an address with `main` opens after PUB. The shipped addresses are: the panel link `https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md` with its anchors (#A7), the Go constant `version.DocsBase` = `https://github.com/cleotev/browser_agent/blob/main/docs/user/` (#A5; `lba doctor` and `lba uninstall` print their guide from it, AM54), the quick start address `https://github.com/cleotev/browser_agent#quick-start`, which is the Go constant `version.QuickStart` (#A5) and `GUIDE` of `install.sh` (#A10), the privacy policy address `https://github.com/cleotev/browser_agent/blob/main/docs/user/PRIVACY.md` (#B6), and the report address `https://github.com/cleotev/browser_agent/issues` (#B1, #B2, #B6). #B7 owns the file `release/addresses.txt` (one address in each line), the test `TestFixedAddresses` (each address that a shipped file holds is in the file, and each line of the file is in a shipped file), and the target `make check-addresses`, which reads each line with `curl -fsI` and fails when one is not 200. PUB and R51 run the target after the push and before the release is made. The stranger recipe of #CC8 reads the same file from the guest and has one judge question for it. |
| AM39 | D23, 10.2 | P3; F59 | **The start of the board is a step of the person** (gate step START). After `m3` and `m4` are in `main`, the person merges `origin/main` into `m5`, pushes, and then runs `/project-orc 15` with the base `m5`. #A0 does not merge and does not push. Its first step is a check: `git merge-base --is-ancestor origin/main HEAD`. On exit 1 it halts with a comment that gives the repair for the person. #A4 also blocks on #A0. For the person: the base check of M4 (#397 on P14) has the same step as the first draft of #A0, so P14 has the same gap. |
| AM40 | S3, AM13 | P4; F2 | **The forward rule covers each line.** The hello part of S3 and AM13 stays. New: when `proto.Decode` refuses a line, `readLoop` of the daemon calls the new function `proto.PeekV(raw []byte) (int, bool)`, which reads only the number `v`. When `v` is there and is not `proto.ProtocolVersion`, the daemon marks the link with the S5 error of the side `the extension`, with that `v` and with the extension release that the link knows, else `unknown`. A host with another version already has its mark from its hello, and the first mark stays. When `v` is absent or equal, the line is a bad line, as today. The extension already reads `v` of each request before each other field (`daemonVersion`, `extension/src/dispatch.ts:393-396`), and one case of the TypeScript test of #A1 pins that. #A1 owns the rule, `proto.PeekV`, and one case of its Go unit test (a response with `v` 6 and a `tab_id` of the type string). #A6 owns the text. The rule has no gate row: a scratch Chrome gives the case only with a second gate copy of the extension (spec 10.1, rule 7). |
| AM41 | D1, UC17 | P5; F42 | **The store reviewer.** The test instructions of #B6 say what the reviewer sees in three cases: on a computer that is not supported or with no program (state H1 with its text), with the program and no client (the normal panel), and with a client (the steps with Claude Code). The sentence "the item needs no account, no payment" goes: the extension needs none, and an MCP client with a model can need one. `docs/store/LISTING.md` gets the heading "Video" with the script of a short screen recording of a real session on a scratch Chrome. A gate subagent makes the file. The person puts it on a video site and gives its address to the dashboard. No new program feature. |
| AM42 | D16, S16 | P6; F45 | **If the person refuses `activeTab`** (path 3 of #C2): #C2 changes the fix of `file_access_off` to "Ask the user. `file_upload` needs the LBA extension from the release zip, with \"Allow access to file URLs\" on.", with each pin, and the user guide names `## Block tools` with `- file_upload` as the way to take the tool out of the list. The person rules on `activeTab` after part 1 of INV-S. |
| AM43 | REL | P7; F14 | **A vulnerability check.** The new target `make vulncheck` runs `govulncheck` at a pinned version on `./cmd/lba`. Gate step REL runs it on the release commit and records the output. A vulnerability that the program reaches fails the step and goes to the person. The step also records that the toolchain line is the newest patch of its minor version. The built extension holds no npm package (research PNN-16), and the record says so. The target is not a part of `make test`, because it sends module names to `vuln.go.dev`. #A5 owns the target and the part "Before a release" of `docs/RELEASE.md`. |
| AM44 | STORE | P8; F17, item 6 | **The license reading.** Before the submission, the person confirms the reading of MPL-2.0 section 3.2 (the suffix list in a store package) and of Apache-2.0 section 4, or names a reader. `docs/store/LISTING.md` of #B6 has the line under "Before the submission", and the part "STORE" of `docs/RELEASE.md` names it. |
| AM45 | CC2, AM14 | F1, F2, F20, F47, F53, F55 | **The rows of CC2.** Four rows. `CC2-lba-newer`: its own home, the client with `start: false`, then `chrome_quit`, the step `["$bin/lba-next", "register"]`, `chrome_start` with `link: false`, the start of the client, and the calls. The host and the daemon then have protocol 6, the extension is the one older side, and the expected text and V2 hold. Its cleanup is `["$bin/lba", "register"]`. `CC2-host-older` (new, the first setup): the client `$bin/lba-next` on the plain home. It expects `version mismatch: the host <VERSION> (protocol 5), the daemon 0.6.0 (protocol 6)` and the fix "Ask the user to quit Chrome and to start it again.". It is the gate proof of rule E6 with another protocol. `CC2-ext-newer`: the client starts first, and then `chrome_quit` and `chrome_start` with `ext-next` and `link: false`, so that the hello with the unknown field reaches an open socket (the hello path, and the minimal case). `CC2-ext-newer-response` keeps the first order (Chrome first, the client after it) and says in its title that it proves the response path. `M5-RUNNER-3` of #A2 takes the order of `CC2-ext-newer`. Spec 17.6 and the `## Chain` block of #A6 state the rule: the first mark of a link stays, so with an older host the result names the host. The sentence of #CC2 that a scratch Chrome cannot give a host of another build goes. |
| AM46 | CC5 | F19, F51, F54 | **The rows of CC5.** An audit `end` line has `source` only for a prompt (spec 17.4, Audit). The audit checks of `CC5-min` and `CC5-full` match `tool` and `code` only, and the criterion follows. The `call` steps prove the source on the MCP result. The `Hands on` line of #A12 says "with no `source` key". |
| AM47 | AM29, AM31 | F5, F12, F23, F24, F26, F34, F43, F48, F52 | **The two amendments that no draft had.** #A5 writes the three steps of AM29 in the part "A release with a new protocol version" of `docs/RELEASE.md`, with the commands (`gh release create v<VERSION> --prerelease`; after the approval, the publish of the item and `gh release edit v<VERSION> --prerelease=false --latest`), the sentence that `releases/latest/download/install.sh` takes only the release with the mark "latest", and the limit of 30 days for a deferred publish (research CWS-14). In that case the first step pushes only the tag to the public repository, and the last step moves the public `main`. #A1 states D11 with AM29 in spec 17.6. AM31 stands, with two changes. (1) The `README.md` of 0.5.0 says that the store item is in review and gives the zip route. #C2 puts the store route with the address of the item in the README of 0.5.1, corrects each text of #B1 and #B6 that KS1 changes, and has a row for KS7 (`docs/user/PRIVACY.md`, "The proof"). `TestReadmeNamesTheStoreID` of #B1 wants that each ID of the README equals `install.ExtensionID`, and #C2 makes it also want one address of the store item. Gate step S2 runs after R51, so its README has the store route. (2) #C2 does not own a statement that KS5 or KS8 changes: those rows run after R51 (AM56). #C2 has "Proves: UC19" and is infrastructure for UC26. Each draft cites each amendment that it applies, and #A1 and #B7 name the full range of the amendments. |
| AM48 | PUB, S1, S2, AM18 | F11, F62 | **Tags, document commits, and the documents of the stranger test.** A pushed tag never moves, and a published asset is never replaced. A code repair after a tag is a new patch version through the steps of R51. If such a release comes before #C2, it takes 0.5.1, and #C2 takes the next number. The public `main` changes only by a release commit or by a document commit: `make public-tree DOCS_ONLY=1` copies only `README.md`, `SECURITY.md`, `CHANGELOG.md`, and `docs/user/`. So the public `main` never names a version with no release. The stranger test reads `README.md` and `docs/user/` from the public `main` at the commit that it records at its start, and the assets from the tag. A document repair after a failed S1 or S2 goes to the public `main` by a document commit, and the one rerun reads the new commit. |
| AM49 | AM8, S13 | F28, F35, F57 | **The PATH line names one file.** `install.sh` prints `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zprofile`. A login shell reads `~/.zprofile` with and with no terminal, and Terminal starts a login shell. The README of #B1, the uninstall guide of #B2, and spec 17.6 have the same file, and the criterion of #B2 ties its text to `install.sh` as that of #B1 does. |
| AM50 | D5, D22, AM4 | F6 | **The draft upload of the person.** The steps, which change no repository file: (1) `make build`. (2) Copy `manifest.json`, `dist/`, `panel.html`, `prompt.html`, `lba.css`, and `icon128.png` of `extension/` to a new folder outside the repository. (3) Write the manifest of the copy with `/usr/bin/jq 'del(.key)'`, and keep its version `0.1.0`, because the store wants a larger version at each later upload. (4) Make a zip with `manifest.json` at its root. (5) Upload it as a new item in the dashboard, and do not submit it. (6) Copy the item ID (32 letters) from the dashboard, and the public key from "Package", "View public key". The two values go to the planner: the ID, and the key with or with no PEM lines. The epic and the "Blocked by" part of #A16 have these steps. |
| AM51 | D25 | F7 | **Row K4.** The pass form: the text of case 1 differs from the texts of cases 5, 6, and 7, and the text of case 5 differs from each other case. Cases 2, 3, 4, and 8 are records with no pass rule: the row writes each text and the state (H1, H2, or H3) that the map of #A7 gives it. The fallback "only H3" stays for the one case that the texts of case 1 and of case 5 cannot be told from the others. |
| AM52 | D7 | F13 | **Withdraw a release, and one given version.** `docs/RELEASE.md` of #A5 gets the part "Withdraw a release": for `lba`, mark the release before as the latest, or mark the bad one as a pre-release, and never delete a tag; for the extension, the rollback of the dashboard, where the version number goes up and the protocol stays; and what the changelog says. The README part "Upgrade" (#B1) and the version parts of `FAULTS.md` (#B2) give the install command of one given release: `curl -fsSL https://github.com/cleotev/browser_agent/releases/download/v<version>/install.sh \| sh`. |
| AM53 | D1, AM7, S12 | F4, F15, F40, F41 | **The zip route.** The README gets the zip from the tag address, `https://github.com/cleotev/browser_agent/releases/download/v<VERSION>/lba-extension-<VERSION>.zip`, and `TestSupportListMatchesTheBuild` wants the version in both places. The README part "Upgrade" has the steps for a copy from the zip (get the new zip, replace the folder `~/lba-extension`, and press the reload control of the card on the Extensions page), and it tells such a person to move to the store item when it is published. `FAULTS.md`, in the part of state V2, says that a copy from the zip does not update. `LIMITS.md` says that Chrome does not update an unpacked copy. `UNINSTALL.md`, step 3, and its check command name the folder `~/lba-extension` and the zip. The S5 fix and the panel copy do not change. |
| AM54 | D10, S9, E5 | F16, F31, F32, F33, F36 | **Help, reports, and news of a version.** The README (#B1) gets the heading "Get help or report a fault" with the report address of AM38 and a pointer to `SECURITY.md` for a security problem. Its part "Upgrade" says that LBA never looks for a new version, gives the two ways to learn of one (watch the releases of the repository; compare line 1 of `lba version` with the extension version, which `lba doctor` prints as a note), and links `CHANGELOG.md`. `FAULTS.md`, "Still not solved" (#B2), gives the report address and says that the output of `lba doctor` names the account and the Chrome profiles, so that the person can cut them. #B2 owns the fault form `.github/ISSUE_TEMPLATE/fault.md`, with the fields of "Still not solved". `lba doctor` (#A8) and `lba uninstall` (#A9) print the full address of their guide from `version.DocsBase`, and the unit test of each command has the address. `SECURITY.md` (#B5) says that a fix goes only into the newest release, that no answer time is promised, and how a fix reaches users. `LISTING.md` (#B6) gets "Support URL" (the report address), "Homepage URL" (the repository), and the line "Trader status: the person declares it". `docs/RELEASE.md` (#A5): `gh release create` takes the changelog entry of the version as the release text; a security release has that mark in its entry; the part "PUB" sets the description of the repository to the first sentence of the README; and the new part "After a release" names the signals with no telemetry (the download counts of `gh release view`, the counts of the store dashboard, the reports) and a date to read them. `LIMITS.md` (#B3) says that the program does not update itself. `CLAUDE.md` and `docs/DEV_SETUP.md` (#B7) name `docs/RELEASE.md`. |
| AM55 | 10.2, AM14 | F21, F22, F25, F27, F29, F56, F58 | **Names between the drafts.** #A5 owns `TestMakeReleaseArchive`. #A8 and #A9 each write a dated part of spec 17.6 with their own line forms and texts. #B7 has one step for the 0.5.0 entry of `CHANGELOG.md` against the merged build. #C2 writes the part "Release 0.5.1" of `docs/RELEASE.md`. New blocks: #B1 and #B6 on #A16, #B5 on #A14, and #CC1 on #A6 and #A7. #A16 lists `README.md` and `docs/store/LISTING.md` in "Files that change", for the case that they exist. Each hop owner has a `## Chain` block: #A11, #A4, #B6, and #C1 get one. The `Serves:` lines of #A10, #A5, #A16, and #A9 name #CC8; those of #A6 and #A7 name #CC1; and that of #A2 names #CC2. The seven small names of F29: #B2 says that the anchor test is the proof and that no row follows the link; the asset route of #A2 does not name the zip; #A2 lists `b6.json`; #B2 cites plan 8.2 and #A7 for the anchors; #CC6 cites "Open notes of the drafting"; the new drafts of #A4 have the names `N1`, `N2`, and up; and `lba-next` leaves the kit list of #A3. |
| AM56 | AM27, AM31 | F23, F52 | **Statements that wait for a gate.** A user document states a fact with its source (a run of M5, or the documents of Chrome) and has no words "not tested". The gate record has the proof. When the record of KS5 or KS8 differs from a statement, the gate files a defect issue with the label `found-by:UC26` or `found-by:UC7`, and that issue corrects the statement and, for KS5, writes the handler of D14 and the panel state V3 through Phase 5.5. So panel state V3 (section 8.1) has the owner "a defect issue of INV-S, part 2, if any". A statement that a row of part 1 measures (KS1 to KS4, KS6, KS7) is corrected by #C2. |
| AM57 | D15, S15, E10 | F39 | **A banned tool in a fix text.** #A12 sets the launch rule of the daemon texts to false when `browser_launch` is banned (`refusals`, `internal/daemon/choice.go`), with one case in its Go unit test. So no daemon text names a banned `browser_launch`. A fix text of the extension can still name a banned tool (for example "Call read_page again."). `LIMITS.md` (#B3) and the user guide (#B4) record this limit. |
| AM58 | E1, E3, E4, AM22 | F49, F50 | **Details of the uninstall.** Part 5 of the stranger recipe (#CC8) gives `lba uninstall` a terminal through `/usr/bin/expect` and answers "y", after a check that the guest has `/usr/bin/expect`. If the guest gives no terminal, the subagent follows the branch with no terminal and step 7 of the guide, and the judge accepts that as the path of the documents. #A9: a folder `sock.removed` of a stopped run counts as "installed" in step 1, and step 3 removes each `lba.host-*.tmp` of the registration folder. The table test has both cases. |
| AM59 | 10.3, 10.4 | F25, F60, F61, F62, F63 | **The gate table.** The new gate step G51 runs G1, G2, IMG, G3, SIZE, and REL again on the release commit of version 0.5.1, which has #C2 and #CC9, before R51. Its record goes in `test/acceptance/M5.md`. The row `CC9-switch` has its run of record there, and its `proves` field has no `T14`. Each part of INV-S names its commands, its cost, and its window. The cells of S1 and S2 name the file `test/acceptance/m5/STRANGER.md` and its parts. S2 runs after R51. The criteria: UC7 and UC12 also name INV-S; UC9 names IMG and S2; UC17 names G1 and IMG; UC19 has the kind A and names G51; EARLIER names G51. IMG also reads `cc4-h1` and `store-panel`, after G1 and after G2. The PUB window names IMG and SIZE. |
| AM60 | 2.8 | F17, F44, F46 | **Deferred items.** Section 2.8 has nine new rows. `FAULTS.md` (#B2), in the part of state H3, says that LBA keeps no log of the host. Spec 17.6 (#A1) says that a stored file with no version field is format 1. `SUPPORT.md` (#B1) says: "Chrome updates itself. A version newer than the tested one is not tested." `docs/RELEASE.md` (#A5) says that each release sets the tested versions from its gate record. |
| AM61 | the epic | F8, F18, F46 | **For the epic.** The wire traces (F8, with the corrections of AM38, AM47, and AM53), the scored checklist (F18, with each gap now covered or deferred), and the state matrix (F46) go in the epic in Phase 6. #CC4 names the matrix. A cell of the matrix whose finding the refutation step removed gets its owner or the word "refuted" with the reason. |
| AM62 | AM27, AM37, AM39, AM41, AM42, AM45, AM48, AM49, AM56, AM58, 10.2 | the notes of the six agents | **Rulings from the round that applied the review.** (1) AM45: the row `CC2-ext-newer` and `M5-RUNNER-3` cannot prove the hello path alone, because the host starts its read of stdin and its scan of the socket folder together (`internal/host/relay.go:60-61`). Each row passes on both paths, and the Go unit test of #A1 is the proof of the hello path. A recorded limit. (2) AM39: the repair text of #A0 for a `project/15` that exists is "merge `origin/m5` into `project/15` and push". #A0 also has the edge #425 (the epic of P14) in "Blocked by", as #397 has #371. (3) AM27: a finding of #B5 has the draft name `TM<n>`, because `F<n>` is a finding of the review. The public `SECURITY.md` names a fix in words and holds no issue number of the private repository. (4) AM56 covers a statement that waits for a gate. The sentence of AM60 for `SUPPORT.md` stays. (5) New blocks: #B2 on #A10, and #B6 on #B1. The PATH criteria of #B1 and #B2 compare with the text table of #A10 in spec 17.6, because the source of `install.sh` holds the line with escape characters. (6) AM41: the recording is a part of gate step STORE. (7) AM37: `docs/store/`, `docs/RELEASE.md`, `.github/`, and `release/*.txt` are public paths. `TestPublicTree` reads the home path from `os.UserHomeDir()`, so the test holds no account name. `TestSpikeOutOfBuild` reads the spike of `research/` only when the file exists. The public tree holds the host name of the author in examples of the spec, in test fixtures, and in the gate records of M1 to M2.2, so in PUB the person reads the tree before the push and rules: keep, or change in `m5` and run REL again. (8) AM48: `make public-tree DOCS_ONLY=1` fails when `VERSION` of `HEAD` differs from `VERSION` of the public tree. (9) AM58: a file `lba.host-*.tmp` with no other LBA file does not count as installed and stays. A recorded limit. (10) AM59: the G51 commit is the release commit of version 0.5.1, which has #C2 and #CC9. (11) AM42: the fix of path 3 also names the switch, for a person with a zip copy whose switch is off. The person gives the ruling on `activeTab` in the record of INV-S, part 1, or as a comment on #C2, and #C2 halts with neither. (12) AM38: `release/addresses.txt` holds full addresses (also the homepage of the listing), and `TestFixedAddresses` leaves out a release address, which gives 404 before the release. |
| AM63 | D29, UC4, UC23, S9, A14, 8.1, 8.2, 10.2, 10.3, 10.4 | #465 | **The details of D29** (accepted 2026-12-02). (1) The state is B9 of the pick block of M2.1, not a state of board H: today B8 shows "LBA could not read the profile list." with no reason (`extension/src/browser_view.ts:25`, `:186-199`). Section 8.2 has its spec block. (2) The contract gets S19 and S20, and #A1 owns them. (3) The new issue #A18 owns `launch.ReadProfiles` (it keeps the permission error with `%w`), `profileList` and the hello key, `localStateFailed`, the store of the key in the extension, B9, the anchor `b9` of `FAULT_ANCHORS`, one Go unit test, one TypeScript unit test, and the gate row `A18-no-access`. (4) A gate row cannot get the refusal of macOS on a scratch Chrome, because the scratch data is in a test folder. A `sandbox-exec` profile that denies the read of `Local State` to the daemon gives the same error ("Operation not permitted"). So the row field `sandbox` of #A14 names a profile file of `test/gate/sandbox/` (`"no-network"` for #A14), and #A18 adds `no-local-state.sb`. `gaterun` refuses a `browser_launch` call only with `no-network`. If row K6 shows that no session runs under `sandbox-exec`, #A18 has no row, and its unit tests and row K14 are the proof (a recorded limit). (5) `lba doctor` gets the check `profiles` as row 5, before `extension`, so it has thirteen checks (#A8). Its fault: `macOS refuses the read of <path>`, with the fix "Give Full Disk Access to this terminal app and to the app that starts your MCP client: System Settings, Privacy & Security, Full Disk Access. Quit each of these apps and open it again. Then start the MCP client again." The doctor runs in Terminal, so it sees only the grant of Terminal: a client app with no grant is a recorded limit. (6) Row K14 of #A3 runs in the guest: the Full Disk Access rows of the TCC database, then the read of `Local State` and a test write in `NativeMessagingHosts`, through `tart exec` and through Terminal, the prompt of macOS if one shows, and the macOS version. If the write from Terminal fails, #A3 halts for the person, because `install.sh` (D2) then needs the grant first. If macOS 26 refuses nothing, the documents say that the refusal is from macOS 27 (the M3 record, 27.0.1). (7) The documents: the quick start (#B1) gives the step, the fault guide (#B2) gets the part "macOS does not let LBA read the profile list" with the anchor `macos-does-not-let-lba-read-the-profile-list`, so the panel has six fixed anchors, and the privacy statement (#B3) says why LBA reads `Local State`. (8) The stranger test (#CC8) records the grants of its guest. If the pick shows B9, the subagent gives the grant by real clicks in System Settings, as the quick start says, and the judge counts that as a step of the documents. (9) CC6 gets case (d). (10) The drafts use the copy of 8.2 before the person approved the mockup of B9. A change of the copy changes 8.2, #A18, #B1, and #B2. (11) From Checks 6, 7, and 11 on this change (2026-12-02): `link: false` on an unpaired home also skips the pairing of the runner (#A2); macOS applies Full Disk Access to a running app only after it quits (from general knowledge), so the copy of B9, S20, and the row `profiles` name the quit, and K14 records it; with two clients the pick works when one can read; with a pairing record `browser_launch` reads no `Local State`; with no record and no extension, S20 comes before `extension_missing`; `UNINSTALL.md` names the grant as a trace; #A1 owns the texts of S19 and S20 in spec 17.6, and #A18 the copy of B9; the row `A8-clean` runs `lba doctor` under the profile `no-local-state`. |
| AM64 | 10.2, AM55 | The check at the filing (2026-12-02) | **Two hop blocks.** `project-orc` reads each `#number` in a `## Blocked by` section as a block, and it halts a chain issue that can start before each hop issue of its row in `## Chain Claims` is merged. Two hops had no block: #A11 of #CC1 (the zip of the Exit, "Serves: #CC8, #CC1") and #B6 of #CC8. So #CC1 blocks on #A11 and #CC8 on #B6. #CC1 moves from wave 9 to wave 10, #CC8 from 10 to 11, and #B7 from 11 to 12. The note of #CC8 that names #B6 and #B7 moves from `## Blocked by` to `## Rollout order`, because its `#B7` made the loop #CC8, #B7, #CC8. No design changes. |

## 12. Next steps

1. Done on 2026-11-30: the person ruled on section 11.1, and the planner applied each ruling to the drafts and to the plan.
2. Done on 2026-12-02: the check of M3 and M4 (section 4.1). TBD-3 is closed. On the word of the person, `origin/main` was merged into `m4` and pushed (724656a).
3. Done on 2026-12-02: D29 is accepted and applied (AM63): the issue #A18 and the changes of #A1, #A3, #A8, #A14, #B1, #B2, #B3, #CC6, #CC7, #CC8, and the epic. Checks 6, 7, and 11 ran on the change.
4. Done on 2026-12-02: the person approved state B9 (mockup version 4, https://claude.ai/artifact/5PvzCQMv4JcL9a5DiHa1dy) with the copy of section 8.2.
5. Given on 2026-12-02: the word of the person for two steps: a branch `m5` from `main` with the four plan documents (a commit and a push, because each issue body links `blob/m5/docs/M5_PROJECT_PLAN.md`), and the filing of the issues. Then Phase 6 (the board and the epic) and Phase 7 (the sign-off page). Done on 2026-12-02: `m5` at ea6f3f3, and the filing of section 13, with AM64, which the person approved before the filing.
6. Done on 2026-12-02: the person approved the sign-off page v1 with the merge policy `auto` and the recommendations of Q1 to Q5 (Q1: the two store values before START; Q2: the halt rule of K14 stays; Q3: M5 closes with S2; Q4: the ruling on `activeTab` goes in a comment on #513; Q5: the person reads the public tree at PUB). The comment `<!-- plan-approved -->` is on #516.
7. Next: the steps 1 and 2 of the person in the epic (the developer account and the draft upload, with the two values in the decisions comment). After `m4` is in `main`: gate step START, then `/project-orc 15 --merge-rollup` with the base `m5`.

## 13. Filed on GitHub (2026-12-02)

The epic is #516. The board P15 has the epic and the 37 issues, each a sub-issue of #516 in wave order, with the Priority P0 (M-A, 25 issues), P1 (M-B, 8 issues), or P2 (M-C, 4 issues). #479 (A0) and #483 (A4) have the label `size:trivial`. Each issue is assigned to the person and has the status Todo. The decisions comment of #516 has `store_extension_id` and `store_public_key` under #495, each with the placeholder for the value. Before the filing, the check of the `## Blocked by` sections found a loop and two hops with no block, and the person approved AM64. The waves below are those of the filed `## Blocked by` sections (the DAG of `project-orc`), counted from wave 0.

| Draft | Issue | Wave | Priority |
|---|---|---|---|
| A0 | #479 | 0 | P0 |
| A1 | #480 | 1 | P0 |
| A4 | #483 | 1 | P1 |
| A2 | #481 | 2 | P0 |
| A5 | #484 | 2 | P0 |
| A16 | #495 | 2 | P0 |
| A3 | #482 | 3 | P0 |
| A12 | #491 | 3 | P0 |
| A13 | #492 | 3 | P0 |
| A17 | #496 | 3 | P0 |
| A7 | #486 | 4 | P0 |
| A9 | #488 | 4 | P0 |
| A14 | #493 | 4 | P0 |
| A15 | #494 | 4 | P0 |
| CC5 | #502 | 4 | P0 |
| B4 | #508 | 4 | P1 |
| A6 | #485 | 5 | P0 |
| CC4 | #501 | 5 | P0 |
| CC7 | #504 | 5 | P0 |
| B3 | #507 | 5 | P1 |
| B5 | #509 | 5 | P1 |
| A18 | #497 | 6 | P0 |
| CC2 | #499 | 6 | P0 |
| A8 | #487 | 7 | P0 |
| CC6 | #503 | 7 | P0 |
| A10 | #489 | 8 | P0 |
| A11 | #490 | 9 | P0 |
| CC3 | #500 | 9 | P0 |
| B1 | #505 | 9 | P1 |
| B2 | #506 | 9 | P1 |
| CC1 | #498 | 10 | P0 |
| B6 | #510 | 10 | P1 |
| C1 | #512 | 10 | P2 |
| CC8 | #511 | 11 | P2 |
| C2 | #513 | 11 | P2 |
| CC9 | #514 | 12 | P2 |
| B7 | #515 | 12 | P1 |
| E | #516 | | |

## 14. The store waiver (2026-12-06)

Status of this section: approved on 2026-12-06. The person gave the ruling P9 and then answered "yes" to the amendments AM65 to AM76 as drafted, with the four choices of the planner that the question named: the texts of AM68, the rows of AM71, UC19 as in AM69, and the license line of AM74. The same "yes" lets the planner change the filed issues and the epic. Checks 6, 7, and 11 then run on the changed filed state, and the sign-off page v2 goes to the person. The person approved the sign-off page v2 on 2026-12-07 with the answer "yes" to the recommendations of its questions Q1 to Q5.

The first text of each decision, of each amendment, and of each table of sections 2 to 13 stays as it is. Read each one with this section. Where this section and an earlier text differ, this section holds.

### 14.1 Ruling of the person (2026-12-06)

| ID | Question | Ruling |
|---|---|---|
| P9 | The M5 plan submits the extension to the Chrome Web Store (D1, D5, D7). Does M5 keep that step? | **No. The store submittal is waived for now.** M5 is a self installation from GitHub. The person chose "waive the store only": `install.sh`, the public release repository, and the stranger test S1 stay. The extension comes from the release zip by "load unpacked". The present extension ID stays. M5 closes with S1. The two other choices were a build from a clone of a public repository, and a build from a clone of the private repository. |

### 14.2 Amendments

| ID | Changes | Text |
|---|---|---|
| AM65 | D1, D7, UC17, section 2.8 | **No store item in M5.** M5 submits nothing to the Chrome Web Store. The person opens no developer account and makes no draft upload (AM50 is withdrawn). The one route of the extension is "load unpacked" from the release asset `lba-extension-<VERSION>.zip`. Section 2.8 gets one row, "To: Later": the store item with its listing (UC17), the store ID (D5), the store package, the path of the reviewer (AM41), `activeTab` (D16), the update of a store copy (UC26, D14, panel state V3), the store rows KS1, KS2, KS3, and KS5, the stranger test S2 with the store route, and the release order with a review (AM29). The research findings CWS-1 to CWS-17 and the drafts of #495, #510, #513, and #514 in `docs/M5_ISSUE_DRAFTS.md` stay as the record for that later step. Those four issues close as "not planned", with a comment that names this amendment, and they leave the board and the sub-issue list of the epic. |
| AM66 | D5, D22, S11, section 7.4, AM4, AM24 | **The extension ID stays.** The ID is `agmbedgicndepfbaimjnlidgbflgijio`, the `key` of `extension/manifest.json` stays, and `allowed_origins` does not change. S11 and the row of the extension ID in the migration plan (7.4) are withdrawn. The markers `{{decision:store_extension_id}}` and `{{decision:store_public_key}}` are withdrawn: each text that had the first one names the ID through `install.ExtensionID`, and the decisions comment of the epic owes no value. `TestReadmeNamesTheStoreID` of #B1 gets the name `TestReadmeNamesTheExtensionID`. The backup of `~/.config/lba/extension-key.pem` (D22) stays a step of the person and has no end, because a later store step can need the key (research CWS-2). |
| AM67 | D3, S12, S14, UC18, AM7, AM27, AM32 | **One zip.** `make package` makes only `lba-extension-<VERSION>.zip`: its manifest keeps `key`, and it holds `LICENSE` and `NOTICE`. There is no `lba-store-<VERSION>.zip` and no folder `release/store/`. The icon set and the `icons` key stay (AM27, AM36), now only for the Extensions page and the toolbar. #A11 gets the title "Extension package: `make package`, the extension zip, the icons, the notices in each artifact, the notice tests, and the public suffix list". UC18 reads "each shipped artifact (the release archive and the extension zip)". Gate step REL makes one zip two times. |
| AM68 | D11, S5, E12, section 8.2 (V2), AM29, AM30, AM47, AM53 | **The version skew texts for an unpacked copy.** Chrome never updates an unpacked copy, so the text "so that Chrome updates the LBA extension" would be false. S5, extension older, gets the fix: "Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome." Panel state V2 keeps its reason. Its step: "Get the extension of the new LBA release and put it in place of the extension folder. Then press the reload control of LBA on the Extensions page." Its help line: "The reload ends a Stop and each answer \"for this session\"." The link to the fault guide stays, and the part of state V2 in `FAULTS.md` gives the commands of the README part "Upgrade". The three other S5 fixes and state V1 do not change. E12 reads: an update of the extension is a step of the person (a new folder and a reload), and the session state is empty after it. A release with a new protocol version is one GitHub release with the program and the zip, and the README part "Upgrade" gives both steps in one order: the install command, the zip, the reload, and a new start of the client. So the three steps of AM29 and of AM47 for `docs/RELEASE.md` reduce to that one release, with no pre-release. #A1 owns the S5 text in spec 17.6, #A6 the fix and the V2 copy, #B1 the README part, #B2 the fault guide, and #A5 the part of `docs/RELEASE.md`. |
| AM69 | D16, S16, UC19, CC9, AM11, AM25, AM42 | **`file_upload` and the file access switch.** An unpacked copy has file access by default, and Chrome shows the switch "Allow access to file URLs" for it (research CWS-15, from the Chromium source; the row `A17-off` proves it on a scratch Chrome). So the manifest gets no `activeTab`, and rule R8 and T17 keep their pins. UC19 gets the tag `changed` and reads: "As a stranger, when \"Allow access to file URLs\" is off for the LBA extension, `file_upload` returns an error whose fix names that setting, so that I never get \"Not allowed\" with no fix." The check, the code `file_access_off`, the message of AM11, and the fix of S16 stay with #A17 and #A1. #A17 proves UC19 with its unit test and its row `A17-off` in G1, and the row has no `proves` entry for CC9. Chain claim CC9 is withdrawn, because it is a claim about a store copy, and #514 closes. The three paths of #C2 and AM42 are withdrawn. The record of AM25 (does Chrome load the extension again at a press of the switch) stays in #A17. |
| AM70 | D14, UC26, E12, panel state V3, AM56 | **The update of the extension.** UC26 moves to section 2.8 with the store. No `onUpdateAvailable` handler and no state V3. The limits page (#B3, UC13) says, with research TMS-23 as its source: Chrome does not update a copy from the zip; the reload of an upgrade ends a Stop, each mask, each session answer, and each `ask_each` mode; and a Chrome restart ends the same state. #B3 has "Proves: UC12, UC13". |
| AM71 | Section 10.3, AM1, AM15, AM16, AM17, AM18, AM56, AM59 | **Gate step INV-G replaces INV-S.** Four rows of INV-S prove claims that have no tie to the store, and they need the release build in a guest (AM2). They stay, with their ids, as gate step INV-G: one part, in a new tart guest, after S1, with the release 0.5.0 of the public repository and the copy from the zip. KS4: what the removal of the extension on the Extensions page removes from `chrome.storage.local` (for `UNINSTALL.md`). KS6: a tool ban of an organization `policy.md` that root owns (AM15). KS7: a session under `sandbox-exec` with the profile of #A14 (AM16). KS8: a second run of the install command on the release build, with the same version 0.5.0: exit 0, `lba version` prints 0.5.0, the registration file does not change, and the next session works. The proof of a change of the version stays with CC3 on the host (the gate archives 0.5.0 and 0.5.1 of #A2), and the first later release repeats KS8 with its new version (AM72). The rows KS1, KS2, KS3, and KS5 are withdrawn. #C1 gets the title "The guest rows: the script of gate step INV-G", the folder `test/acceptance/m5/guest/` with `INV-G.md`, `inv-g-rows.json`, and `inv-g.sh`, and the line "Proves: infrastructure for UC7, UC10, UC12, UC20". When a record differs from a statement of a user document, the gate files a defect issue with the label `found-by:UC10` (KS4), `found-by:UC20` (KS6), `found-by:UC12` (KS7), or `found-by:UC7` (KS8), and that issue corrects the statement (the rule of AM56, now for each row). |
| AM72 | D7, section 9, section 10.3, AM1, AM18, AM48, AM59 | **The release order, and the close.** The order: the code and the documents; the security review; REL; PUB with the release 0.5.0; S1; INV-G. The gate steps STORE, G51, R51, and S2 are withdrawn. M5 makes no version 0.5.1, and #C2 closes. Its part "Release 0.5.1" of `docs/RELEASE.md` becomes the part "A later release", which #A5 owns: the gate steps G1, G2, IMG, G3, SIZE, and REL on the release commit, the public commit and the tag, `make check-addresses`, the release, the compare of each published asset with the REL record, and KS8 with the new version in a guest. A code repair after a tag follows that part (AM48). Milestone M-C has UC2 and UC22, and its exit is: the public repository exists with the release, S1 passes, and INV-G is recorded. **M5 closes when S1 passes and INV-G is recorded.** |
| AM73 | UC2, UC9, UC10, UC22, CC1, CC8, S1, AM58 | **S1 takes the uninstall.** UC2 gets the tag `changed` and reads: "As a stranger, I install the extension from the release zip with \"Load unpacked\", and the native messaging file accepts its ID, so that the extension connects with no other step by hand." The stranger recipe of #CC8 has one run, S1: the parts 1 to 4, then the uninstall guide with `lba uninstall` on a terminal through `/usr/bin/expect` (the uninstall steps of part 5, AM58), then the judge. The second guest and the store route of part 5 are withdrawn. The hops of CC8 read: the quick start -> `install.sh` -> the release zip ("Load unpacked") -> the client entry -> the first site prompt -> T8 -> the uninstall guide. In the hops of CC1, "the store origin" reads "the origin of the extension ID". S1 takes about 105 minutes. |
| AM74 | UC17, D18, AM27, AM31, AM37, AM41, AM44, AM47, AM54, IMG | **No store listing.** #B6 closes. `docs/store/` leaves the public paths of AM37, the image `store-panel` leaves gate step IMG, and `b6.json` leaves the list of #A2. The README names no store: the sentence "the store item is in review" of AM31 and AM47 is withdrawn, and the zip route is its one route. `PRIVACY.md` is the privacy statement and no longer the policy of a store item. The part "After a release" of `docs/RELEASE.md` names the download counts and the reports. The license reading of AM44 moves to PUB: before the push, the person confirms the reading of MPL-2.0 section 3.2 and of Apache-2.0 section 4 for the release zip and for the public tree, or names a reader. |
| AM75 | Section 10.2, section 13, AM14, AM55, AM64 | **Blocks and waves.** #495 leaves "Blocked by" of #498, #505, #511, and #515, and #510 leaves that of #511 and #515. No other block names a closed issue. #511 moves from wave 11 to wave 10, and #515 from 12 to 11. The board has the epic and 33 issues: P0 (M-A) 24, P1 (M-B) 7, and P2 (M-C) 2. |
| AM76 | The epic #516 | **The epic.** The steps of the person before START: one step, the backup of the key (AM66). The registry, the chain claims, the gate criteria, the gate steps, the state matrix (the row "The store item" becomes "The extension copy": none -> loaded from the zip (CC1, S1) -> older than the program (V2, CC2) -> replaced and loaded again (README "Upgrade", `LIMITS.md`) -> removed (`UNINSTALL.md`, KS4)), and "Out of scope" follow this section. The decisions comment has no open value. The sign-off page gets version 2 from the changed filed state, and the person approves it before `/project-orc 15`. |

### 14.3 The issue list after the waiver

Closed as "not planned": A16 (#495), B6 (#510), C2 (#513), CC9 (#514).

| Draft | Issue | Change |
|---|---|---|
| A0 | #479 | The facts that it checks lose the store items. |
| A1 | #480 | S5 (AM68), E12, no S11, S14 as AM67, no marker, the code `file_access_off` stays. |
| A2 | #481 | No `b6.json`. The gate archives 0.5.0 and 0.5.1 stay (CC3). |
| A3 | #482 | Text only: the rows that named INV-S name INV-G or nothing. K1 to K14 do not change. |
| A4 | #483 | The intake does not serve UC17. |
| A5 | #484 | No store zip in `release/`. `docs/RELEASE.md`: no part "STORE", the part "A later release" (AM72), one release for a new protocol version (AM68), and the license line at PUB (AM74). |
| A6 | #485 | The fix of an older extension and the V2 copy (AM68). |
| A7, A8, A9, A10 | #486 to #489 | Text only: S2, INV-S, and #495 leave the citations. |
| A11 | #490 | One zip, and the new title (AM67). |
| A12, A14, CC5, CC7 | #491, #493, #502, #504 | KS6 and KS7 are rows of INV-G. |
| A13, A15, A18 | #492, #494, #497 | Text only, or no change. |
| A17 | #496 | Proves UC19 alone (AM69). No path of #513. |
| CC1 | #498 | No block on #495. The origin of the extension ID. S1, not S2. |
| CC2 | #499 | The fix of AM68 in its rows. |
| CC3 | #500 | KS8 as AM71. |
| CC4, CC6 | #501, #503 | S1 in place of S2. |
| B1 | #505 | No block on #495. No "in review" sentence. The test name of AM66. The upgrade part of AM68. |
| B2 | #506 | The V2 part of the fault guide (AM68). The uninstall guide names the zip copy only. KS4 through INV-G. |
| B3 | #507 | The limits of AM69 and AM70. Proves UC12, UC13. |
| B4 | #508 | `file_access_off` in the reference and the guide, with no path 3. |
| B5 | #509 | The threat model has no store part. |
| CC8 | #511 | One run, S1, with the uninstall (AM73). No block on #495 and #510. |
| C1 | #512 | The guest rows, INV-G (AM71). |
| B7 | #515 | No block on #495 and #510. The records of S1 and INV-G. The spec and `CLAUDE.md` say that the store is waived. |
| E | #516 | AM76. |

### 14.4 The gate steps after the waiver

START, INV, G1, G2, IMG, G3, SIZE, REL, and PUB stay as in section 10.3, with these changes: G1 has no run of record in G51; IMG has no image `store-panel`; REL makes one zip; and PUB has the license line of AM74. Then:

| Step | Command | What it runs | Who | Time (estimate) | On a failure |
|---|---|---|---|---|---|
| S1 | `test/acceptance/m5/STRANGER.md`, the parts 1 to 5, then the check command of part 4 and the judge of part 7 | The stranger test in a new tart guest: `install.sh` from the public release, the extension by "load unpacked" from the release zip, Claude Code, T8, and then the uninstall guide with `lba uninstall` on a terminal (AM73). | A gate subagent, and a second subagent as the judge. The person puts a model credential in the guest. | About 105 minutes. Cost: Claude Code usage for 5 tasks, 2 runs each. Window: after PUB, with the computer idle and unlocked, one live run at a time. | A step from outside the documents fails the step. The document issue repairs it, and a document commit puts the repair on the public `main` (AM48). One rerun. |
| INV-G | `test/acceptance/m5/guest/INV-G.md`, with `bash test/acceptance/m5/guest/inv-g.sh stage <dir>` | The rows KS4, KS6, KS7, KS8, and KS9 in a new tart guest, with the release build 0.5.0 and the copy from the zip (AM71, and 14.6). | A gate subagent | About 60 minutes. Cost: the usage of the gate subagent, no model call through LBA, and one guest place. Window: after S1, with the internet in the guest, the computer idle and unlocked, one live run at a time. | A record that differs from a user document becomes a defect issue of the gate (AM71). |

### 14.5 The gate criteria after the waiver

The rows UC17 and UC26 leave the table (deferred, section 2.8). Each other row of section 10.4 stays, with these changes:

| ID | Criterion | Kind | Proved by |
|---|---|---|---|
| UC2 | The extension from the release zip connects to the installed program with no other step by hand. | A | A11, CC1, S1 |
| UC7 | A second run of the install command gives the new version to the next session. | T | A10, CC3, G2, INV-G |
| UC9 | `lba uninstall` removes each LBA file that is not data of the person, asks about the logs, and LBA does not come back. | T | A9, CC4, G2, IMG, S1 |
| UC10 | The uninstall guide removes each other trace. | A | B2, S1, INV-G |
| UC11 | The fault guide has each fault of the registry, and each panel link goes to its part. | UC | B2, INV-G |
| UC12 | The program and the extension open no network connection of their own, and the privacy statement says what LBA stores. | T | A14, CC7, B3, G1, INV-G |
| UC19 | With "Allow access to file URLs" off, `file_upload` returns `file_access_off` with the fix that names the setting, and with it on the file goes to the page. | T | A17, G1 |
| UC20 | A banned tool leaves the list, a call returns `tool_blocked` with its source, and no page loads. | T | A12, CC5, G1, INV-G |
| UC22 | A clean guest with only the public documents installs LBA, and at least 9 of the 10 T8 runs pass, with each task passed one time or more. | A | CC8, S1 |
| EARLIER | The earlier gate targets pass on the M5 code, and each tool list stays under 3,000 tokens. | T | G3, SIZE |

### 14.6 Rulings of the planner from the application and from the checks (2026-12-06)

Seven agents applied section 14 to the bodies of the epic and of 31 issues (#492 and #497 needed no change). Then one agent with no part in the edit ran Checks 6, 7, 8, and 11 again on the filed state. It found no blocker, 7 faults, and 9 notes. Each ruling below is the choice of the planner. The person sees the list on the sign-off page v2.

| ID | From | Ruling |
|---|---|---|
| W1 | Check 7 | **UC6 has new words.** "When the store updates the extension" is false after the waiver. UC6 gets the tag `changed` and reads: "As a stranger, when my extension and my `lba` are of different releases, the error names both release versions, the older side, and the upgrade step, so that I can fix the skew." The epic, #480, #485, and #499 have it. |
| W2 | Check 6 | **Two states of a copy from the zip had no owner.** "Developer mode" goes off, and the folder of the copy is moved or removed. Both get a row in the state matrix of the epic. The README (#505, step 3) says that the folder and "Developer mode" must stay. The fault guide (#506, the part "The extension is not connected") names both as causes. `lba doctor` (#487) prints a fault for a profile whose entry names a folder with no `manifest.json`: `<label> (<directory>), the folder of the extension is gone: <path>`, with its fix. What Chrome does in both states is from general knowledge, so the new row KS9 of INV-G records both in the guest, with the label `found-by:UC11` for a record that differs. UC11 also names INV-G. |
| W3 | Check 6 | **The one upgrade path of the extension gets a run.** No row replaced the folder and pressed the reload control. KS8 gets a second half: the three commands of the README part "Upgrade" with the same zip, one press of the reload control, and a record of the bind, of a saved "Always allow" answer, and of the session state. INV-G has five rows (KS4, KS6, KS7, KS8, KS9) and takes about 60 minutes. #C1 has "Proves: infrastructure for UC7, UC10, UC11, UC12, UC20". |
| W4 | The application | **The folder of the copy is a path of a same-user program.** With "load unpacked" as the one route, a program that runs as the person can change the files in `~/lba-extension`, and Chrome loads them at its next start. The threat model (#B5) names it as the seventh act of the part "A program that runs as you". It is a recorded limit, as each same-user path (research fact 15). |
| W5 | The application | **The uninstall read of S1.** The read after the uninstall guide names the folder `~/lba-extension` in the place of the folder of a store copy, which a copy from the zip never has. So the read has five paths, in #CC8 and in the part "Check" of `UNINSTALL.md` (#B2). The Exit of CC8 also says that each read after the uninstall guide finds nothing. |
| W6 | The application | **`release/addresses.txt` has four lines** (#B7): the quick start address, the fault guide address, the uninstall guide address, and the report address. Only the store listing held the repository address and the address of `PRIVACY.md`. |
| W7 | The application | **The guest kit** (#C1). KS4 also loads the folder again after the removal and records the bind prompt and the site prompt, which KS3 did before. The kit has no `## Chain` block, because #C1 was a hop only of CC9. |
| W8 | The application | **Small texts.** #A0 skips the citations of the four withdrawn drafts. #A2 has no `cc9.json`. In `docs/RELEASE.md` (#A5), "Withdraw a release" has no step of its own for the extension, and "A later release" has eight steps. #A8 keeps its case for a store install as a reader with a unit test and no gate proof. #A17 has the heading "Receives and hands on" in the place of "Chain". The title of #CC8 names S1 only. The hops of CC1 name #A1 and #A11. The not-got list of spec 17.6 (#A1) also has AM64. |
| W9 | The application | **The mockup of panel state V2 is not changed.** Its frame has the copy of AM30. #A6 says that the copy of AM68 holds where the frame differs. |
| W10 | Check 8, note | **Not changed.** `install.sh` prints no line about the extension zip after an upgrade (#A10): state V2 names the step when the protocols differ. Three faults that are older than the waiver stay as they are: #A2 lists UC21 as served and leaves `a18.json` out of one list, and the REL row has no cost and no window. |

