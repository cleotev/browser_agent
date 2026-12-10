# Security: the threat model of LBA

Release 0.5.0. Review of 2026-12-08.

This document is the security review of the first public release of LBA (Local Browser Agent). It names three attackers: a hostile web page, a hostile program on this computer, and a hostile MCP client. For each one it states what LBA protects, where the code enforces it, which test proves it, and what stays a limit. The page [LIMITS.md](LIMITS.md) states each limit for a user. This document links its parts and does not repeat them.

How to read the tables. "Enforced in" names a file from the root of the repository, with the line numbers of this release. "Tested by" names a Go test function, a test file of the extension, or a gate row. A gate row is a test on a real Chrome, beside your own Chrome, and it is cited as its rows file and its id. A row of the investigation, such as row K9, is a run of record in `test/investigate/m5/records-m5.md`.

To report a security problem, see [Report a security problem](#report-a-security-problem).

## What LBA protects

LBA lets an MCP client drive your own Chrome, where you are signed in. It protects four things:

1. **Your signed-in sessions in Chrome.** The agent works only in its own tab group. It does not see or change your other tabs, and it uses a site only after you allow that site.
2. **Your secrets file.** The agent can put a value of the file into a field of the site of that value. The agent never gets the value.
3. **The content of your pages.** The agent reads a page only on a site that you allow. LBA sends what it reads only to the MCP client that asked, and it starts no network connection of its own.
4. **Your word.** LBA asks you before a site is used, before a purchase or a sign-up, and before a download. A page cannot answer for you.

## The parts and the links

LBA has five parts and four links:

```
MCP client
   |  MCP over stdio
daemon: lba mcp           one for each client; the client starts it
   |  one Unix socket for each daemon, in a folder of yours
host: lba host            Chrome starts it for the extension
   |  native messaging of Chrome
extension                 the LBA extension in your Chrome profile
   |  the Chrome debugger
agent tabs                the tab group of each client
```

The daemon runs these checks: the argument check of each call, the loop breaker, the audit log, the detector of hostile page text, the read of the secrets file, the tool list, and the tool ban of a policy file.

The extension runs these checks: the tab owner check, Stop, the handover state, the open dialog of a tab, the block lists, the site prompt, the protected prompts, and the site check and the mask of a secret. It runs them in one order for each request (`extension/src/checks/pipeline.ts`).

The host is a relay. It adds the name of the socket of the client to each line, and it runs no check of a call.

So a program that speaks to the extension through its own host skips each check of the daemon, and the checks of the extension still run. The part [A program that runs as you](#a-program-that-runs-as-you) has the record.

## Attacker 1: a hostile web page

What the attacker controls: each text, each name, the title, and the address of a page that the agent reads, also in a frame of the page. The page can also start a download, open a tab, and change itself after a read.

| ID | Claim | Enforced in | Tested by |
|---|---|---|---|
| W1 | The extension leaves no mark that a page can find: no content script, no host permission, no `web_accessible_resources`, and no `externally_connectable`. | `extension/manifest.json:11` | `extension/test/manifest.test.ts`; the step T17 of `test/acceptance/m2_chrome.sh` on a real Chrome |
| W2 | Each check that limits what page text can cause runs in the extension, in one order: owner, stop, state, dialog, block, site, protected. The site check asks for each page tool on a site with no saved answer, and the protected check runs for `navigate`, `tab_open`, `act`, `form_fill`, and the site step of a secret. | `extension/src/checks/pipeline.ts:56`, `:66-68`, `:79-91`; `extension/src/checks/site.ts:27` | the order: `extension/test/pipeline.test.ts`; each step on a real Chrome: `test/acceptance/m22/rows/cc8.json`, the row `CC8-pick` (owner); `test/acceptance/m22/rows/cc9.json`, the row `CC9-stop` (stop); `test/acceptance/m22/rows/cc6.json`, the row `CC6-hand-over` (state); `test/acceptance/m22/rows/cc4.json`, the row `CC4-navigate` (block); `test/acceptance/m22/rows/cc1.json`, the row `CC1-decline` (site); `test/acceptance/m22/rows/cc2.json`, the row `CC2-click` (protected) |
| W3 | Each text that a page controls is data. It is in a `page` block with `untrusted: true`, and the daemon refuses a block without that mark. The `instructions` text of the server is fixed. The detector of the daemon puts a tab in the mode "ask each action", and no control message can turn that mode off. | `extension/src/tab_read.ts:22`; `internal/daemon/result.go:60-61`, `:359-361`; `internal/daemon/mcp.go:12`, `:27`; `extension/src/tab_mode.ts:47-53` | `TestComposeBadInner`; `TestMCPInitializeAndList`; `extension/test/tab_mode.test.ts`; `test/acceptance/m22/rows/cc7.json`, the rows `CC7-marked`, `CC7-visible`, and `CC7-hidden` |
| W4 | A secret goes only to a field on its site, and the model never gets the value. The daemon refuses a frame whose site differs from the top site, and only the daemon adds the value to a call. | `internal/secrets/secrets.go:80-93`; `internal/daemon/tool_secret.go:79-108` | `TestTypeSecretLookupRules`; `TestTypeSecretNoValueOnFailures`; `TestTypeSecretMasksLaterResults`; `test/acceptance/m22/rows/cc5.json`, the rows `CC5-login`, `CC5-mask`, `CC5-other-host`, and `CC5-frame` |
| W5 | The pages of the extension write each page text and each client text as text, with no HTML sink, and the extension has no network call. | `extension/src/view_parts.ts:4`, `:14-15`; `extension/manifest.json:12` | `extension/test/pages.test.ts` |

### Limits against a hostile page

- The patterns of a purchase or a sign-up miss some buttons, and a page can rename a button: [Protected actions](LIMITS.md#protected-actions).
- A page with a neutral name and a neutral path from its first load gives no signal: [Protected actions](LIMITS.md#protected-actions).
- A node of size zero or outside the screen is not found as hidden: [Hostile page text](LIMITS.md#hostile-page-text).
- The detector misses some hostile texts and marks some harmless ones: [Hostile page text](LIMITS.md#hostile-page-text).
- The protections lower the risk and do not remove it: [The risk that stays](LIMITS.md#the-risk-that-stays).
- A site can still see some traces of the agent: [What a site can still see](LIMITS.md#what-a-site-can-still-see).
- An agent tab with no debugger link is tied to a download only by its origin and a call of the last 10 seconds. Such a tab is one after Cancel on the debugger bar, one after Stop and Resume until its next call, and a tab that an agent tab opened, before its first call. A download that the page of such a tab starts later, or from another origin with no referrer, is not held and not asked (from the code, `extension/src/downloads.ts`; that a link with no referrer gives a download with no referrer is from general knowledge of Chrome). A tab with the link gets each download held. See also [Downloads](LIMITS.md#downloads).

## Attacker 2: a hostile program on this computer

Two cases have two answers. LBA stops a program of another user of this Mac. LBA cannot stop a program that runs as you.

### A program of another user

| ID | Claim | Enforced in | Tested by |
|---|---|---|---|
| L1 | Another user cannot open a socket of LBA or read its state. The state folder and the socket folder must be real folders of this user with the mode 0700, the socket has the mode 0600, and the daemon closes a peer with another user id. The host runs the same folder check. | `internal/paths/dir.go:23-42`; `internal/daemon/socket.go:40-65`, `:70-88`; `internal/peer/peer.go:22-44`; `internal/host/relay.go:50-53` | `TestCheckOtherUID`; `TestPeerCheckFailClosesPeer`; `TestEnsureDirWrongMode`; `TestEnsureDirOtherOwner`; `TestEnsureDirSymlink`; `TestFirstRunFoldersUmask` |
| L2 | LBA does not read a secrets file or a policy file that another user can change. The secrets file and its folder must be yours, with no bit for a group or another user. A policy file of yours must have no write bit for a group or another user. The organization file and its folder must belong to root, and the file cannot be a link. | `internal/safefile/safefile.go:35-69`; `internal/secrets/secrets.go:30-32`, `:99`; `internal/policy/file.go:40-46` | `TestOpenModes`; `TestOpenFolderOwner`; `TestLookupChecks`; `TestReadOrganizationChecks`; `test/acceptance/m22/rows/cc5.json`, the row `CC5-unsafe`; `test/acceptance/m22/rows/cc4.json`, the row `CC4-org` |

### A program that runs as you

LBA cannot stop a program that runs as you. It has your user id, so the modes of the files and the folders do not stop it. macOS asks before a program reads some folders, such as Desktop, Documents, and Downloads, and it does not ask for `~/.config` or `~/Library/Application Support`, where LBA keeps its files.

What such a program can do, each with its record:

1. **Read the secrets file, the pairing file, and the audit log.** The check of the secrets file is a check of the owner and of the mode (`internal/safefile/safefile.go`), and the owner is you. The pairing file and the audit log have the mode 0600 and no check when LBA reads or writes them (`internal/pairing/pairing.go`, `internal/audit/audit.go`).
2. **Start its own `lba mcp` with any client name.** The flag `--client-name` sets the name (`internal/config/config.go`). The name is a label, and the path of the program that started `lba mcp` is a label too: a wrapper shows as the wrapper. The program can also put a socket of its own in the socket folder: the host connects to each socket of that folder and does not check the program behind it (`internal/host/watch.go`), so the program speaks to the extension as a client, with no check of the daemon. A socket with the number of a client that ended gets a new tab group and none of the old tabs. A `tab_open` of the client that ended, if it still runs, can add its tab to the tab set of the new client with that number (from the code).
3. **Speak to a daemon socket as a host.** The daemon takes each peer with your user id as a host link, and it has no other check (`internal/daemon/socket.go`). Row K9, part b: a host hello that `nc -U` sent on the socket of a live daemon got the hello of the daemon back.
4. **Reach the extension through its own host with a changed registration file.** The registration file names the program that Chrome starts for the extension, and it is a file of yours. Row K9, part c: a host of its own behind a changed registration file read the hello of the extension and sent a call, and the site prompt of the extension still held: the page did not load before an answer.
5. **Change the storage files of the extension.** Row K10: a copy of the storage folder of the extension from the profile of another home gave a site the answer "Always allow", and the call of that site passed with no prompt. So a program that writes these files can add a saved site answer. The same store holds the answer "allow" of a site category (`extension/src/store.ts`), so the same write can end the "ask each action" mode of a category.
6. **Change the files of the extension.** You load the extension from the folder of the copy from the release zip, and Chrome loads it from that folder at each start (from general knowledge of Chrome). A program that changes a file of that folder changes the extension.
7. **Move the config folder of a client with `LBA_HOME`.** The variable moves the folder of `config`, `policy.md`, and `accounts.md` for each `lba mcp` that has it (`internal/paths/paths.go`). A client entry with its own folder has its own settings and its own policy file.

**What a fake host gets.** A program on a daemon socket, as a host, gets the hello of the daemon: the client name, the client path, the block lists, and the profile list. When it sends an extension hello with the browser id of the pairing file, its link is the newest link of that browser, and the daemon sends it the calls of its client. With no other browser connected, any browser id is enough. These calls hold the text that the agent types and the value of each `type_secret`. The daemon takes the site that the host reports for a field, so a fake host can get the value of each site of the secrets file. The fake host can answer with any result, with text outside the `page` block. Row K9, part a, ran this before the origin check below: `lba`, started with another origin, relayed each call of a live daemon to the program that started it, and a request held the test secret value.

**What a fake host skips.** A host of its own speaks to the extension with no daemon, so it skips each check that only the daemon has: the argument check, the loop breaker, the audit log, the detector and the tab mode that it sets, the memory of the secret values that the daemon sent, the switches `screenshots` and `launch`, the tool ban, and the rule that only the daemon adds a secret value to a call. The checks of the extension still run for it: the tab owner check, Stop, the handover state, the open dialog of a tab, the block lists that it sent, the site prompt, the protected prompts, and the site check and the mask of a secret.

**What the origin check closes.** Chrome starts the host with the origin of the extension as the only argument (row K13). `lba` starts the host from an origin argument only when the argument is the origin of the LBA extension. For each other origin it writes one line to stderr, `lba host: this origin is not the LBA extension`, and exits with code 1, before it makes a folder or opens a socket.

| ID | Claim | Enforced in | Tested by |
|---|---|---|---|
| L3 | `lba` starts the host from an origin argument only when the argument is the allowed origin. The mode word `host` is outside this claim, and it is a limit. | `internal/install/install.go:34`, `:41`; `cmd/lba/main.go:55-62` | `TestAllowedOrigin`; `TestOtherOriginIsRefused`; `test/acceptance/m5/rows/a15.json`, the row `A15-origin` |

**What the origin check does not close.** The mode word `host` still starts the host with no origin check: `lba host` relays the lines of its standard input to each daemon socket. So a program of yours can pass the check: it starts `lba host` itself, or it gives the allowed origin itself. The check also does not close items 3 to 7 above.

**What still limits such a program.** When it works through the real `lba` and the real extension, only the prompts that you answer limit it. A program that also writes the storage files of the extension can add a saved site answer (item 5), and then the site prompt does not ask for that site. The protected prompts of the rules of a click, a target, a file, and the clipboard still ask, because the extension saves no answer of a protected prompt: an allow serves one call. The prompt "ask each action" of a site category is the exception: the same write can allow the category, and then that prompt does not ask (item 5). See also [A program on your computer](LIMITS.md#a-program-on-your-computer).

## Attacker 3: a hostile MCP client

What the attacker controls: each tool call and its arguments, its own name, and its own entry, which sets the flags and the environment of `lba mcp`. A client with a shell tool or a file tool is also a program that runs as you (attacker 2), and it can reach the browser around LBA.

| ID | Claim | Enforced in | Tested by |
|---|---|---|---|
| C1 | A call with a wrong argument stops in the daemon with `bad_args`, before any message to the browser. A `secret` that a client sends is an unknown field. | `internal/daemon/args.go:46-91`; `internal/daemon/tools.go:352-354`; `internal/daemon/tool_secret.go:103-104` | `TestAuditSecretFromClient`; `test/acceptance/m22/rows/cc5.json`, the row `CC5-type` |
| C2 | A client reaches only the tabs of its own group: a tab of another client or of you gives `unknown_tab`, which names no other tab. | `extension/src/checks/pipeline.ts:79-82`; `extension/src/dispatch.ts:284-291` | `extension/test/dispatch.test.ts`; `extension/test/tabs.test.ts`; `test/acceptance/m22/rows/cc8.json`, the row `CC8-pick` |
| C3 | The environment of a client cannot move Chrome or the state folder: `browser_launch` gives Chrome one flag and a fixed environment, and the home folder comes from the user record. The variable `LBA_HOME` moves only the config folder, which is a limit. | `internal/launch/start.go:27-45`, `:58`; `internal/paths/paths.go:45-54` | `TestCommandArgsR9`; `TestCommandEnv`; `TestPathsIgnoreFakeHOME`; `TestLBAHomeMovesConfigOnly`; `TestNoTagIgnoresTestRoot`; gate step REL, which finds no test tag in the release build |
| C4 | After 3 identical failed calls with no success between them, the daemon refuses the fourth, and a decline of yours counts as a failure. Stop ends each call of each client. | `internal/daemon/loop.go:25`, `:233`, `:250-255`; `extension/src/checks/pipeline.ts:87-91`; `extension/src/stop.ts:59-71` | `TestLoopFourthRefused`; `TestPromptLoopCounts`; `test/acceptance/m22/rows/cc9.json`, the rows `CC9-count` and `CC9-stop`; `test/acceptance/m22/rows/m22.json`, the rows `T18-seed` and `T18-noseed` |

### Limits against a hostile client

- The client entry sets the flags `--screenshots`, `--profile`, and `--client-name`, and the variable `LBA_HOME`, which moves the config folder. So `screenshots` off and `launch = false` are choices of the client entry, and not protections against a client: [What your MCP client can do around LBA](LIMITS.md#what-your-mcp-client-can-do-around-lba).
- A saved site answer, "Always allow" or "Allow for this session", serves each client on this computer, not only the client that asked: [Site permissions](LIMITS.md#site-permissions).
- The secret path has limits: a short value is not replaced in later results, the memory of the typed values belongs to one client session, and a key with no "password" in its name goes into each text field of its site: [Secrets](LIMITS.md#secrets).
- The audit log is a plain file of yours, with no guard against a change, and it holds the calls of LBA only: [The audit log](LIMITS.md#the-audit-log).
- The block lists of each live client bind each live client, because the extension uses the lists of all its clients together. A client entry with its own config folder and its own `policy.md` can block a site for the other clients. A file only adds rules, so it cannot turn a prompt off.
- The loop breaker counts only identical failed calls, and a call that passes clears each count. It stops a model that repeats one call. It does not stop a client that changes an argument of each call.

## The release and the update

- **No test hook in the release build.** The test hooks of LBA are in the source files with the build tag `lbatest`, and the release build has no such tag. Gate step REL reads the tags of the built program with `go version -m` and fails on the tag (`docs/RELEASE.md`, part "REL").
- **The checksum.** The install command gets the archive and its SHA-256 checksum from the same release, and it stops when they differ. This finds a damaged download. It does not prove where the archive comes from, because the checksum comes from the same place.
- **No Apple signature.** The program has the ad hoc signature of the Go linker, and Apple did not notarize it. The install command gets it with `curl`, which sets no quarantine mark, so macOS starts it (row K5).
- **The registration file.** `lba register` writes the native messaging file of Chrome with the mode 0644, in a folder of yours (`internal/install/install.go`). The file names one extension origin, so it limits which extension can start the program. It does not limit which program the extension gets: a program of yours can change the file (see item 4 above).
- **The update of the extension.** Chrome does not update a copy of the extension from the release zip. An update is a step of yours: a new folder and a press of the reload control, and the part [Upgrade](../../README.md#upgrade) of the README has the steps. The reload ends the session state of the extension, such as a Stop, each answer "for this session", and each "ask each action" mode of a tab: [What ends when the extension updates or Chrome starts again](LIMITS.md#what-ends-when-the-extension-updates-or-chrome-starts-again).
- **The extension ID.** The ID of the extension comes from the public key in `extension/manifest.json`, so each copy of the extension has the same ID. The registration accepts each extension with that ID. The key is public, so a folder of yours with another extension and that key gets the same ID.

## The organization policy

An organization can put a policy file at `/Library/Application Support/lba/policy.md`. The daemon reads it only when root owns the file and its folder and no group or other user can write them (`internal/policy/file.go`). The file adds block lists, patterns, and tool bans, and it cannot turn a prompt off.

The organization file and its tool ban bind only a real `lba`. The daemon reads the file, and its lists reach the extension only in the hello of the daemon. The tool ban does not leave the daemon at all: the daemon takes a banned tool out of the tool list and refuses its call with `tool_blocked` (`internal/daemon/tools.go`, `internal/daemon/policy.go`, `internal/daemon/loop.go`; `TestLoopBlockedTool`). The extension holds no rule of the organization of its own. A person who runs another program gets no ban, and so does a build with the test tag that runs with a test folder, because it reads the organization file from that folder (`internal/paths/paths.go`). So the ban is a control for a cooperative install, and not a control against the person at the computer. A managed preference of Chrome, which a person cannot change, is not in this release.

## The tools for files, the clipboard, and developers

- **`eval_js`** runs a script of the client in a page. It is in the tool list only with the config key `eval_js = true`, and each call also needs the switch "Page scripts" of the side panel. The switch turns off at Stop, when Chrome quits, and at a reload of the extension, so an update of the extension also turns it off (`extension/src/page_scripts.ts`). A script meets no protected prompt and no mode "ask each action": the switch is the one consent for what a script does in the page.
- **`file_upload`** has the path check of the daemon: it refuses a file of a folder of keys, of passwords, of LBA, or of the data of Chrome, and the secrets file, also after it resolves each symbolic link (`internal/uploads/path.go`). Each upload asks you. The check does not see a hard link to a file of such a folder, or a change of the file between the check and the read of Chrome: [The tools for files, the clipboard, and developers](LIMITS.md#the-tools-for-files-the-clipboard-and-developers).
- **`network_read`** masks the values of the headers `Authorization`, `Proxy-Authorization`, `Cookie`, and `Set-Cookie` before it keeps a request in its list (`extension/src/network.ts`). It masks no other header.
- **The clipboard.** A `clipboard` read and the paste key of `act` ask you each time. You share the clipboard of macOS with the agent.

## Pairing is not access control

The pairing gives a Chrome profile a name for LBA, so that a client can choose a profile. It is no protection:

- An unpaired browser runs each tool. With one connected browser and no choice of a profile, LBA uses it, paired or not.
- A decline of the pairing stops no tool.
- The site permission is the access control: the agent reads or changes a page only on a site that you allow.

## Open questions

The research for this review left eleven questions open. Each row has the result and its record, or the words "not established" with the reason. A row of the investigation is in `test/investigate/m5/records-m5.md`, with its date and the Chrome version.

| Question | What it asks | Result | Record |
|---|---|---|---|
| TMS-G1 | Can a program of yours give a site the answer "Always allow", or allow a site category, by a write to the storage files of the extension? | Yes. A copy of the storage folder of the extension from the profile of another home gave a site the answer "Always allow", and the call of that site passed with no prompt. The answer "allow" of a category is in the same store. See [A program that runs as you](#a-program-that-runs-as-you), item 5. | Row K10, 2026-12-07 |
| TMS-G2 | Which registration file wins when the file of the user and a file for the whole system both exist? | Not established. No run is planned, and LBA writes only the file of the user. | None |
| TMS-G3 | Can an item of the Chrome Web Store keep the ID of the extension? | Not established. This release has no store item, and the ID stays the ID of the key in `extension/manifest.json`. | None |
| TMS-G4 | When does Chrome install an update of the extension while the native port is open? | Not established. This release has no store item, and Chrome does not update a copy of the extension from the release zip. | None |
| TMS-G5 | Does Chrome check the files of a store extension against a local change, and which warnings does the install show? | Not established. This release has no store item. | None |
| TMS-G6 | Which prefix does Homebrew use, and does the host start through a linked path? | Closed. This release has no Homebrew channel: the install command puts the program at `~/.local/bin/lba`. Chrome started the host through a linked path, and the registration file kept the linked path. | Row K1, 2026-12-07 |
| TMS-G7 | Do the fake host on a daemon socket and the host behind a changed registration file work as the read of the code says? | Yes, both. A host hello on a daemon socket got the hello of the daemon, and a fake host that `lba` relayed got each call and the test secret value. A host behind a changed registration file reached the extension, and the site prompt still held. The origin check now refuses the start of `lba` with another origin, and the other paths stay open. See [A program that runs as you](#a-program-that-runs-as-you). | Row K9, 2026-12-07, on the code before the origin check; `test/acceptance/m5/rows/a15.json`, the row `A15-origin` |
| TMS-G8 | Which findings of the tests with real clients and models bear on the threat model? | Those tests found seven defects of LBA. Three touched a protection, and each is fixed in this release: the prompt window hid the buttons "Always allow" and "Decline" below a scroll, the download hold also asked for old items of the download history, and the CAPTCHA check missed a widget that showed after the load. The other four touch no protection. | `test/acceptance/M3.md`, the list of the defects of LBA in its last part |
| TMS-G9 | The rules of the site permission, the protected actions, the downloads, and the hand over, and the four modules that the research did not read. | The four modules hold the rules, with two findings and one limit. The prompt router and the grants: no finding. The downloads: one finding (RV17) and one limit (RV18). The protected actions: one finding (RV21). See the rows RV17 to RV23. | This review, the part [Review record](#review-record) |
| TMS-G10 | Is there a test for "no HTML sink" and for "no network call"? | Yes. The extension test `extension/test/pages.test.ts` finds an HTML sink and a network API in the source of the extension. `TestNoNetworkImports` and `TestSocketsAreUnixOnly` find a network package and a dial or a listen that is not a Unix socket in the source of `lba`. A gate row runs a session in a sandbox that ends a process at a network connection. | `test/acceptance/m5/rows/a14.json`, the row `A14-sandbox` |
| TMS-G11 | Can a new socket file with the number of a gone client take the tab group of that client? | No. At the end of a client the extension drops its tab set and its group record, detaches its tabs, and renames its group `disconnected` with the client name. A new client with the same id gets a new group, and the old tabs are in no tab set, so it cannot reach them (`extension/src/group.ts`; `extension/test/group.test.ts`). Two small exceptions keyed to the id are the rows RV17 and RV23. A program of yours can already start its own `lba mcp`, so this gives it nothing more. | This review, the part [Review record](#review-record) |

## Review record

One row for each finding of the research, of the investigation, and of the review of the code. The status is one of three forms: `fixed`, with the change in words; `limit`, with the part of this document or of [LIMITS.md](LIMITS.md) that states it; or `new issue`, with the name of the draft of a later change. A row of a file that the review read and found no fault in has the words "read, no finding".

| ID | Finding | Attacker | Status |
|---|---|---|---|
| RV1 | `lba` started the host for each first argument with the prefix `chrome-extension://`, so a program could start a host for another origin. | A program that runs as you | fixed: `lba host` refuses an origin that is not the allowed origin |
| RV2 | A program of yours can connect to a daemon socket as a host. With a paired browser id it gets the calls of that daemon, with the text that the agent types and the value of each `type_secret`, and it can answer with any result (row K9). | A program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), items 3 and "What a fake host gets" |
| RV3 | The mode word `host` starts the host with no origin check, so a program of yours can pass the origin check. | A program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), "What the origin check does not close" |
| RV4 | A program of yours can change the registration file and give the extension a host of its own, which skips each check of the daemon. The checks of the extension still run, and the site prompt held (row K9). | A program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), item 4 and "What a fake host skips" |
| RV5 | A program of yours can give a site the answer "Always allow", or allow a site category, by a write to the storage files of the extension (row K10). | A program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), item 5; [A program on your computer](LIMITS.md#a-program-on-your-computer) |
| RV6 | A program of yours can change the files of the extension in the folder that you loaded. | A program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), item 6 |
| RV7 | The client name and the client path are labels, not a proof of the client. | A hostile MCP client; a program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), item 2 |
| RV8 | The config file has no check of its owner or its mode, and `LBA_HOME` moves the config folder, so the client entry chooses the settings and the policy file of its daemon. | A hostile MCP client | limit: [Limits against a hostile client](#limits-against-a-hostile-client) |
| RV9 | A saved site answer serves each client, not only the client that asked. | A hostile MCP client | limit: [Site permissions](LIMITS.md#site-permissions) |
| RV10 | The secret path has limits: a short value is not replaced in later results, the memory of the typed values belongs to one client session, and a key with no "password" in its name goes into each text field of its site. | A hostile MCP client | limit: [Secrets](LIMITS.md#secrets) |
| RV11 | The audit log is a plain file of yours, with no guard against a change. | A hostile MCP client; a program that runs as you | limit: [The audit log](LIMITS.md#the-audit-log) |
| RV12 | The block lists of each live client bind each live client. | A hostile MCP client | limit: [Limits against a hostile client](#limits-against-a-hostile-client) |
| RV13 | The loop breaker does not stop a client that changes an argument of each call, and a call that passes clears each count. | A hostile MCP client | limit: [Limits against a hostile client](#limits-against-a-hostile-client) |
| RV14 | The reload of an update of the extension ends the session state: a Stop, each answer "for this session", each "ask each action" mode of a tab, and each mask of a secret field. | A hostile web page; a hostile MCP client | limit: [What ends when the extension updates or Chrome starts again](LIMITS.md#what-ends-when-the-extension-updates-or-chrome-starts-again) |
| RV15 | The tool ban of a policy file binds only a real `lba`. | A program that runs as you | limit: [The organization policy](#the-organization-policy) |
| RV16 | The pairing is no access control: an unpaired browser runs each tool, and a decline of the pairing stops no tool. | A hostile MCP client | limit: [Pairing is not access control](#pairing-is-not-access-control) |
| RV17 | `extension/src/downloads.ts`: when a client ends while a download of its tab is held, and a new client comes with the same id, your answer to that download goes to the new client as the event `download_done`. The rule of the downloads says that no event goes out at that answer. | A program that runs as you | new issue TM1 |
| RV18 | `extension/src/downloads.ts`: an agent tab with no debugger link is tied to a download only by its origin and a call of the last 10 seconds. Such a tab is one after Cancel on the debugger bar, one after Stop and Resume until its next call, and a tab that an agent tab opened, before its first call. So a download that its page starts later, or from another origin with no referrer, is not held and not asked. | A hostile web page | limit: [Limits against a hostile page](#limits-against-a-hostile-page) |
| RV19 | `extension/src/prompt_router.ts`: read, no finding. An answer comes only from the pages of the extension, one answer serves only its own prompt, and "Always allow" saves only the site that the prompt showed. | A hostile web page; a hostile MCP client | read, no finding |
| RV20 | `extension/src/grants.ts`: read, no finding. A grant is keyed by the client, the prompt, and the call, and it ends after its call or after 120 seconds, so a grant of one client serves no other client. | A hostile MCP client | read, no finding |
| RV21 | `extension/src/checks/protected.ts`: `act` `type` at a `point` clicked the node at that point with no protected check. A page that put an editable element inside a "Buy now" button could so get a click of the button with no prompt (from the code). A tab in the mode "ask each action" still asked. | A hostile web page | fixed: a type at a point meets the click rules of the protected step |
| RV22 | `extension/src/group.ts`, the orphan code: read, no finding. A new client with the id of a gone client gets a new group and none of the old tabs (TMS-G11). | A program that runs as you | read, no finding |
| RV23 | A `tab_open` of a gone client that is still running can add its tab to the tab set of a new client with the same id (from the code). | A program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), item 2 |
| RV24 | The host connects to each socket of the socket folder and does not check the program behind it, so a program of yours can put a socket there and speak to the extension as a client with no check of the daemon. | A program that runs as you | limit: [A program that runs as you](#a-program-that-runs-as-you), item 2 |
| RV25 | A script of `eval_js` meets no protected prompt and no mode "ask each action", so the switch "Page scripts" is the one consent for what a script does in a page. | A hostile MCP client | limit: [The tools for files, the clipboard, and developers](#the-tools-for-files-the-clipboard-and-developers) |

## Report a security problem

Use the private vulnerability report of GitHub: open the tab "Security" of the repository `cleotev/browser_agent`, then press "Report a vulnerability". Only the maintainers see the report. Do not report a security problem in a public place, such as the issues of the repository. Put no secret, no password, and no private address in a report.

What to expect:

1. **A fix goes only into the newest release.** An older release gets no fix.
2. **No answer time.** LBA promises no time for an answer or for a fix.
3. **How a fix reaches you.** A fix comes in a new release. Its entry in `CHANGELOG.md` starts with the line `Security release.`. Run the install command again for `lba`, and get the new zip of the extension by the part [Upgrade](../../README.md#upgrade) of the README. LBA never looks for a new version itself, so watch the releases of the repository `cleotev/browser_agent`.
