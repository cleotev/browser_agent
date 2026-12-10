# Privacy statement

This statement is for the program `lba` and the Chrome extension Local Browser Agent, version 0.5.0. Date: 2026-12-08.

LBA (Local Browser Agent) lets an MCP client on this computer use your Chrome. In this statement, "the agent" is that client and its model, and "a tool call" is one use of an LBA tool by the agent.

## In short

LBA has no server, no account, and no telemetry. LBA starts no network connection of its own. LBA stores its data only on this computer. The content of the pages that the agent reads goes to your MCP client, and your client can send it to a hosted model.

## What "of its own" means

"Of its own" means: LBA starts no connection that a tool call or the person did not ask for. The person is you, at this computer.

A tool call can make Chrome load a page, and that load is a connection of Chrome. Chrome also keeps its own traffic: its updates, its sync, and the pages that you open (from general knowledge of Chrome). LBA does not change that traffic.

The extension talks to the program `lba` over the native messaging port of Chrome, and the program talks to your MCP client over standard input and output. Both links stay on this computer.

## What goes to your MCP client

Each result of a tool call goes to your MCP client. A result can hold:

- the name of the browser, the name of this computer, the Chrome profile, and the Chrome version;
- the address and the title of a page, its text, and the names of its controls;
- a screenshot of a page, when screenshots are on;
- the text of the clipboard, after you allow the read;
- the list of the downloads of the agent, with their file names, their paths on this computer, and their addresses;
- with the developer tools on, the console text of a page, the list of its requests with their headers, and the path of a recording;
- with page scripts on, the result of a script in the page.

LBA puts no value of the secrets file in a result of its own. A page can still show a value as text, and a short value then goes to the client (see "Secrets").

LBA does not control what the client does with a result. A client with a hosted model sends the result to the provider of the model. Read the privacy terms of your client and of its model provider.

## Files that LBA writes

| Path | What it holds | Mode | How to remove it |
|---|---|---|---|
| `~/.local/bin/lba` | The program. `install.sh` puts it there by a rename, and a second run of the script replaces it the same way. The script gets the download in a temp folder `lba-install.*` in `$TMPDIR`, or in `/tmp` with no `TMPDIR`, and it copies the new program to the name `.lba-install.<pid>` in `~/.local/bin` before the rename. Each end of the script removes both. The script makes `~/.local/bin` when it is absent, and it changes no shell file. | 0755 | Delete the file. `lba uninstall` keeps it and names it. |
| `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json` | The registration. It tells Chrome where the program `lba` is, and that only the LBA extension may start it. With the program file `~/.local/bin/lba`, it is one of the two files of LBA outside the folders of LBA. When the folder `NativeMessagingHosts` is absent, LBA makes it with the mode 0700. | 0644 | `lba unregister`, or `lba uninstall` |
| `~/Library/Application Support/lba/` | The state folder, with the files below. | 0700 | `lba uninstall` removes it when it is empty |
| `sock/<pid>.sock`, in the state folder | One socket for each live client session, where `<pid>` is the process ID of its `lba mcp`. The folder `sock` has the mode 0700. | 0600 | Each socket goes at the end of its session. `lba uninstall` removes the folder `sock`. |
| `audit.jsonl`, in the state folder | The audit log (see "What the audit log holds"). | 0600 | `lba uninstall` asks you, or `lba uninstall --remove-logs` |
| `audit.jsonl.1`, in the state folder | The older audit lines, after the rename at 50 MiB. | 0600 | As `audit.jsonl` |
| `pairing.json`, in the state folder | For each paired browser: its browser ID, its label, and its profile folder. | 0600 | `lba uninstall` |
| `pairing.lock`, in the state folder | An empty file for the lock of `pairing.json`. | 0600 | `lba uninstall` |
| `recordings/<UTC time>-tab<id>.gif`, in the state folder | One GIF for each recording of `record_gif`, for example `20261208T101530Z-tab123.gif`. LBA never removes a recording. The folder `recordings` has the mode 0700. | 0600 | Delete the file. `lba uninstall` removes the folder when you let it remove the logs. |
| `~/.config/lba/`, or the folder of `LBA_HOME` | The config folder. LBA makes the folder when it is absent, and it writes no file in it. | 0700 | Remove it yourself. `lba uninstall` keeps it. |

While LBA writes `lba.host.json` or `pairing.json`, it writes a temporary file beside it (`lba.host-*.tmp` or `pairing-*.tmp`) and then renames that file into place. `lba uninstall` renames the folder `sock` to `sock.removed` before it removes it.

LBA writes no log file. The program writes its messages to standard error, and your MCP client can keep them in a log of its own.

## Files that LBA reads and never writes

- `~/.config/lba/config`: the settings of `lba mcp`.
- `~/.config/lba/policy.md`: your policy file, with your block lists, your category sites, and your tool bans.
- `~/.config/lba/accounts.md`, or the file that the config key `secrets_file` names: the secrets file.
- `/Library/Application Support/lba/policy.md`: the policy file of an organization.
- `~/Library/Application Support/Google/Chrome/Local State`: the file of Chrome with the names of the profiles and the profile that you used last. LBA reads only these values. In a test run of LBA of 2026-12-02 on macOS 27.0.1, macOS let LBA read this file only after the app that starts the MCP client got Full Disk Access. In a test run of 2026-12-07 on macOS 26.6.2, the read needed no such grant.

With `LBA_HOME` set, the first three files are in that folder. You make the first three files.

`lba doctor` reads these files too. It runs only when you start it, it prints what it finds on your terminal, and it writes no file:

- `Secure Preferences` and `Preferences` in each profile folder of Chrome, for example `~/Library/Application Support/Google/Chrome/Default/Secure Preferences`: the entry of the LBA extension. `lba doctor` reads only the `path` of that entry, the folder of the extension.
- `manifest.json` in the folder of the LBA extension that the entry names: the version of the extension.
- The folder `Extensions/agmbedgicndepfbaimjnlidgbflgijio` in each profile folder: the names of its folders, which give the version of an extension from the Chrome Web Store.
- `/Applications/Google Chrome.app/Contents/Info.plist`: the version of Chrome.

LBA reads no other file of Chrome.

With `file_upload`, LBA checks the path of the file that the agent names, and Chrome reads that file and sends it to the page. LBA asks you before each upload.

## What the audit log holds

The audit log is `audit.jsonl` in the state folder. It has two lines for each tool call, a `start` line and an `end` line, and each line is shorter than 4096 bytes. A longer line is cut, and it gets `"truncated": true`.

- Both lines have the keys `event`, `ts` (the time), `id`, `client`, `client_path`, `tool`, and `url`.
- A `start` line also has `args`, the arguments of the call.
- An `end` line also has `ms`, `code`, `method`, `masked`, and `cdp` (the names of the Chrome commands that the call sent). After a prompt it has `rules`, `source`, `answer`, `joined`, and `site`. The `end` line of `browser_status` has the state and the counts of the policy files: `user_policy`, `organization_policy`, `user_policy_rules`, `user_policy_skipped`, `organization_policy_rules`, `organization_policy_skipped`, `user_policy_tools`, and `organization_policy_tools`.

LBA masks these parts with `***` before it writes a line:

- each query value of an address, a fragment, and the user part of an address;
- an address that does not parse, and the rest of an address of the kinds `about:`, `blob:`, `data:`, `javascript:`, and `view-source:`;
- each argument that is not on the list of its tool. Each text that the agent types, sends, or searches for is off the list, and so are the clipboard text and the script of `eval_js`.

These parts stay in the file:

- the scheme, the host, the port, and the path of each address, and the names of the query keys;
- the name of the client and the path of the client program;
- the site of a prompt, its rules, and your answer;
- the key name of a secret, never its value;
- the path of a file that `file_upload` sent;
- the tab IDs, the refs, the actions, and the key names of `act`.

So a token in a path or in a host of an address stays in the file.

The file has the mode 0600. At 50 MiB, the file becomes `audit.jsonl.1`, and LBA keeps one old file. The check runs only at the start of a client session, and a session that is live keeps its file. So two sessions that are live for a long time can make the two files larger than 100 MiB together. LBA never sends the file.

## What the extension stores in Chrome

The extension stores its state in the storage of the profile, in two areas:

- `chrome.storage.local` stays in the profile: `browser_id`, `site_always`, and `category_allow`.
- `chrome.storage.session`: each other key below. Chrome empties this area at its end and at a reload of the extension (from the Chrome documents of `chrome.storage`).

The extension uses no `chrome.storage.sync`, so no value of LBA goes to a Google account through the storage sync. When you remove the extension, Chrome removes the data that the extension stored (from general knowledge of Chrome).

| Key | Area | What it holds |
|---|---|---|
| `browser_id` | local | A random ID of this browser, which the program records in `pairing.json`. |
| `site_always` | local | The sites that you allowed with "Always allow". |
| `category_allow` | local | The categories that you allowed in the side panel. |
| `clients` | session | For each connected client: its name, its program path, the label and the profile folder of its browser, the names of the Chrome profiles, and the protocol version and the release version of its `lba`. |
| `tab_sets` | session | The tab IDs of the agent tabs of each client. |
| `gone` | session | The clients that ended or were lost. |
| `host_error` | session | The last fault of the link to the program, for the side panel. |
| `groups` | session | The tab group of each client in each window. |
| `client_colors` | session | The order of the clients, for the colors of their tab groups. |
| `prompts` | session | The prompts that wait for your answer, with their site and what they show. |
| `prompt_window` | session | The ID of the prompt window. |
| `call_ring` | session | The last 200 calls, for the call list of the side panel: the tool, the action, the site, the times, and the status. It holds the key name of a secret, never its value. |
| `popups` | session | The host of each agent tab that has no tab group. |
| `left_group` | session | The last tab that left the group of a client. |
| `stopped` | session | The time of a Stop. |
| `shortcut` | session | The keys of the Stop shortcut, for the side panel. |
| `dialog_tabs` | session | The title of each tab with an open dialog of the page. |
| `site_session` | session | The sites that you allowed with "Allow for this session". |
| `grants` | session | Each "Allow once" that waits for its call, and each kept decline, for 120 seconds at most. |
| `tab_safety` | session | For each agent tab: its state, the mode "ask before each action" with the text that the detector found, the controls that matched a protected action, the masks of the fields that got a secret, and a handover. |
| `declined_targets` | session | The addresses of the targets that you declined, with no query and no fragment. |
| `secret_attempts` | session | The count of the password fills of each site. |
| `held_downloads` | session | The downloads that wait for your answer. |
| `category_state` | session | The state of each category, for the side panel. |
| `download_log` | session | For each client, its last 50 downloads: the file name and path, the address, the state, and the tab. |
| `page_scripts` | session | The state of the switch "Page scripts". |
| `network_tabs` | session | The tabs whose requests `network_read` lists, with their client. The list of the requests is in the memory of the extension only. |
| `recording_tabs` | session | The tabs that `record_gif` records, with counts. The frames are in the memory of the extension only. |

Chrome, and not the extension, saves each tab group of the agent as a saved tab group, with its title and the address and the title of each tab (test runs of LBA on Chrome 156 on 2026-11-07). By the Chromium source, Chrome syncs a saved tab group with your Google account when sync is on for saved tab groups. [LIMITS.md](LIMITS.md#the-tab-groups-that-chrome-saves), "The tab groups that Chrome saves", has the details.

## Secrets

The secrets file is a plain file of yours. LBA reads a value at a `type_secret` call, or for a secret field of `form_fill`, and sends it only to the extension, which types it only on its site. LBA puts the value in no result of its own, in no audit line, and in no log. The audit log holds the key name and the site, never the value. If a page shows the value as text, LBA replaces it with `***` in later results when the value has 6 or more characters. A value of fewer than 6 characters that a page shows goes to the client, and so does a value that another client session typed ([LIMITS.md](LIMITS.md#secrets), "Secrets").

## The proof

Three checks prove that LBA starts no connection of its own:

- The Go test `TestNoNetworkImports` of `cmd/lba/egress_test.go`: no package of LBA imports `net/http`, `crypto/tls`, `net/smtp`, or `net/rpc`.
- The Go test `TestSocketsAreUnixOnly` of the same file: each dial and each listen of LBA is on a Unix socket, which stays on this computer.
- The extension test "no src file uses a network API" of `extension/test/pages.test.ts`: no source file of the extension uses `fetch`, `XMLHttpRequest`, `WebSocket`, `sendBeacon`, `EventSource`, `importScripts`, `WebTransport`, or `RTCPeerConnection`. The manifest of the extension also has `connect-src 'none'`. In a test run of LBA of 2026-12-07 on Chrome 158, Chrome refused a `fetch` of the extension worker with this key. That the key also stops the other connections of the worker and of the pages of the extension is from general knowledge of the CSP standard. The key does not limit the load of an image, a font, a media file, or a frame (from general knowledge of the CSP standard).

The three source tests read the text of the code of LBA: a call through another name of a network package passes the Go tests, and a name that the code builds at run time passes the extension test.

One run: the gate row `A14-sandbox` runs a session of LBA under a `sandbox-exec` profile of macOS that ends a process at each network operation but one on a Unix socket. Each call of the session must pass, and a control connection under the same profile must be ended. This run uses a test build of LBA. In a test run of 2026-12-07 on macOS 26.6.2 with Chrome 158, a test build ran a session under the same profile: each call passed, no `lba` process ended, and the control connection was ended.

The program file holds the network code of its MCP library, and LBA runs that library over standard input and output only.

## Data that LBA handles

LBA handles these kinds of data: website content, web browsing activity, authentication information, and form data. For example, the text of a page is website content, the addresses in the audit log are web browsing activity, a value of the secrets file is authentication information, and a value that the agent types into a form is form data.

LBA handles them on this computer, for the one purpose of the extension: to let your MCP client use your Chrome. The author of LBA gets none of them. LBA does not sell them and does not use them for another purpose.

## How to remove your data

[UNINSTALL.md](UNINSTALL.md) says how to remove each file and each stored value of LBA.

## Changes and questions

A change of this statement comes with a release, and [CHANGELOG.md](../../CHANGELOG.md) names it. Questions go to the issues of the repository: https://github.com/cleotev/browser_agent/issues.
