# Developer setup

These steps set up a development copy of the LBA extension in Chrome. The first release is macOS arm64 and Google Chrome only. They also register the program and add the MCP client entry. Do the sections in order, through "MCP client entry". The sections after it are for later use: the config file, Stop and Resume, the faults of the M2.1 tools, a new build, and a move or a removal.

## Extension ID

The ID is fixed, because `extension/manifest.json` holds the `key` field. It stays the same on each computer and in each folder.

Extension ID: `agmbedgicndepfbaimjnlidgbflgijio`

## Clone

The repository is private, so you need a GitHub account with access. The work for M2.1 is on the branch `m2.1`.

```sh
git clone --branch m2.1 https://github.com/cleotev/browser_agent.git
cd browser_agent
```

Run the commands in this file from this folder.

## Build

The build needs Go 1.27 and Node.js with npm. `make test` also needs a Node.js version that runs `.ts` files with no flag, which is 22.18 or later (from general knowledge). Node.js 26.11.1 is the verified version.

```sh
make build
```

Git ignores `extension/dist/`, so build before you load the extension. The manifest points to `dist/worker.js`, and Chrome cannot start the worker if this file is missing.

`make build` writes the program `lba` in the repository root. Git ignores this file too. The first build needs the network, because Go gets its modules and `npm ci` gets the packages of the extension.

If an older build of LBA already runs on this computer, also do "After a new build" after `make build`.

Chrome must be version 125 or later (`minimum_chrome_version` in the manifest). Only `make gate-tools` and the gate targets that depend on it need `swiftc`. The build and the load steps do not. `swiftc` comes with the Xcode Command Line Tools (from general knowledge).

To check the copy, run these. They start no Chrome.

```sh
make test
make vet
```

## The extension key (one time, already done)

The key was made on 2026-11-04. The private key is at `~/.config/lba/extension-key.pem`, with mode 600, in a directory with mode 700. It is not in git, and it must stay out of git. There is no backup of this file. Do not copy it into the repository. `TestNoPrivateKeyTracked` fails if a key file is tracked.

A new clone does not make a key. The public part in `manifest.json` is sufficient to build and load the extension.

If the private key is lost, do not make a new key. The build, the load step, and the extension ID use only the public part in `manifest.json`, and no code in this repository reads the private file. So every step in this file still works. A packed `.crx` with this ID needs the private key (from general knowledge, unverified). M1 to M4 use "load unpacked", so they pack nothing.

**Do not make a new key.** A new key changes the extension ID, and a new ID breaks `allowed_origins` in the native messaging registration file.

This record shows the recipe that made the key. It refuses to overwrite a key that exists. Its output is the `key` value in the manifest.

```sh
(
  set -eu
  umask 077
  key="$HOME/.config/lba/extension-key.pem"
  mkdir -p "$(dirname "$key")"
  chmod 700 "$(dirname "$key")"
  if [ -e "$key" ]; then echo "refusing to overwrite $key" >&2; exit 1; fi
  openssl genrsa -out "$key" 2048
  chmod 600 "$key"
  openssl rsa -in "$key" -pubout -outform DER | base64 | tr -d '\n'
)
```

The ID is the first 32 hex digits of the SHA-256 of the public key in DER form, with the digits 0 to f changed to the letters a to p.

## Load unpacked

1. Open `chrome://extensions`.
2. Turn on Developer mode.
3. Click Load unpacked.
4. Choose the `extension/` folder of this repository.
5. Compare the ID on the extension card with the ID at the top of this file.

If the IDs are different, stop. Do not continue until you find the cause.

## Pin the toolbar icon

1. Click the Extensions icon (the puzzle piece) in the Chrome toolbar.
2. Find Local Browser Agent.
3. Click its pin icon.

## Register the program

Chrome starts the native host from a registration file.

```sh
./lba register
```

It prints `registered <program> in <file>`. The file is `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json`, and its `path` value is the full path of this `lba`. A new `make build` in this folder keeps that path, so it needs no new registration.

## Restart Chrome

Quit Chrome (Command-Q), then open it again. The extension connects to the native host at browser start, so a restart makes it use the new registration.

These two steps change your real Chrome, so a person does them. A test or an agent must not run `./lba register` or `./lba unregister`, or restart this Chrome. A gate run uses a scratch Chrome (`test/gate/README.md`).

## Test profile

Keep tests away from your usual browsing data.

1. Click your profile icon in the Chrome toolbar, and add a new profile.
2. Name it so that you can recognize it as the test profile.
3. Do the steps in "Load unpacked" and "Pin the toolbar icon" in this profile too. An unpacked extension is loaded for one profile only.

This profile needs no second `./lba register`. The registration file is outside the profile folders, so it serves each profile (from general knowledge, unverified).

## MCP client entry

The server key is `lba`. The client starts `lba mcp` itself, so the entry holds the full path of the program.

For Claude Code:

```sh
claude mcp add --scope user lba -- "$PWD/lba" mcp
```

The command form comes from `claude mcp add --help` (verified 2026-11-05). No run of this entry with `lba` is recorded yet.

To check the entry, start a new client session, open Chrome in one profile that has the extension, and ask the client to call `browser_status`. The result has a `browser` key (`name`, `label`, `os`, `host`, `profile`, `chrome_version`) and a `result` key (`paired`, `protocol_version`, `extension_version`, `group`, `permissions`), and `label` and `profile` are `null` for an unpaired browser. In M2.1, `protocol_version` is 2, and `permissions` is `"loopback only (M2.1)"`. While the agent is stopped, `result` also has `stopped: true` (see "Stop and Resume"). An unpaired browser still runs the tools.

- `no_browser`: no connected browser. Check that Chrome is open in a profile that has the extension, and that you did "Register the program" and "Restart Chrome".
- `ambiguous_browser`: two connected browsers and no choice. Follow the `fix` text. With two unpaired browsers, it says to close the windows of the other profile.

Two actions bind a browser and set `paired` to `true`. One is a confirm of the prompt that `browser_launch` opens (spec section 17.1, Bind). The other is a profile pick in the side panel, which counts as the confirm (spec section 17.3, Profile pick, item 4):

1. Click the LBA icon in the toolbar to open the side panel.
2. In the block "This browser", click "Pick a profile". If a profile is already recorded, click "Change".
3. Select the profile of this browser, and type a label of 1 to 40 characters.
4. Click "Save".

`browser_status` then shows the label in `label`. A pick needs a running MCP client. With no client, the button is off, and the panel shows "Start an MCP client, then pick again."

M2.1 has twelve tools. Seven come from M1: `browser_status`, `browser_launch`, `tab_open`, `tab_close`, `tab_list`, `navigate`, and `page_text`. Five are new: `read_page`, `find`, `act`, `wait_for`, and `screenshot`. `screenshot` is in the tool list only with screenshots on, and `browser_launch` only with `launch` on, which is the default (see "Config file"). So the default list has eleven tools.

### Hermes

The config keys and the `-t` rule are verified on the stand-in (`PROXY_TEST.md` section 9: Hermes docs 2026-10-27, runs 2026-10-28). They are unverified on `lba`. No Hermes run with real `lba` has happened, so `--client-name hermes` through Hermes is unverified too. The `args` list form below is inferred from the key names, and it is unverified.

Stdio servers go under `mcp_servers` in `$HERMES_HOME/config.yaml`. The default is `~/.hermes/config.yaml`.

```yaml
mcp_servers:
  lba:
    command: /full/path/to/browser_agent/lba
    args: ["mcp", "--client-name", "hermes"]
```

- `command` must be a full path, because only the `env` block of the entry reaches the server process.
- `lba mcp` needs no `env` block, because it gets the home folder from the user record and not from `HOME` (code read, 2026-11-05). If you use `LBA_HOME`, put it in that block. `browser_launch` gives Chrome the same short environment plus `HOME` (code read, 2026-11-05). Whether Chrome runs well with it is unverified.
- Use the bare key in the `-t` list, for example `-t file,memory,lba`. On the stand-in, `mcp-shim` was rejected and the bare key worked. The full `hermes` command line around `-t` is not recorded.
- Leave the built-in `browser` toolset out of the `-t` list. It owns `browser_navigate`, `browser_click`, `browser_snapshot`, and `browser_type`, and Hermes drops an MCP tool whose name a built-in toolset owns. Whether a built-in name matches `browser_status` or `browser_launch` is unverified (spec section 11).
- If no server shows, run `hermes mcp test lba` first. The Hermes venv needs the `mcp` Python SDK.
- `/reload-mcp` reloads the entry. `tools.tool_search.enabled: off` sends every tool eagerly.

## Config file

`lba mcp` reads the file `~/.config/lba/config` when it starts. With `LBA_HOME` set, the file is `$LBA_HOME/config`. `LBA_HOME` must be an absolute path. A missing file is normal. Each line is a key, `=`, and a value: `true`, `false`, an integer, or a double-quoted string. Blank lines and `#` comments are allowed. A bad line or an unknown key gives one warning on stderr, and the other lines still apply.

| Key | Flag of `lba mcp` | Default | Meaning |
|---|---|---|---|
| `screenshots` | `--screenshots` | `false` | `true` adds the tool `screenshot` to the tool list. |
| `quiet_ms` | `--quiet-ms` | `1500` | The limit, in ms, of the wait for a quiet page after `act`, `navigate`, and `wait_for`. 0 to 10,000. A larger value becomes 10,000, with a warning. |
| `launch` | none | `true` | `false` removes `browser_launch` from the tool list. |
| `profile` | `--profile` | no choice | A profile folder, such as `Default`. With a choice, only the browser whose pairing record has that folder counts (spec section 17.1, Browser choice). |

The file also takes the key `secrets_file`, a double-quoted path. M2.1 reads it and does not use it yet.

The order is: the `quiet_ms` of an `act` call, then the flag, then the file, then the default. For example, this line turns on screenshots for each new `lba mcp`:

```
screenshots = true
```

To turn on screenshots for one client only, put `--screenshots` after `mcp` in its entry. For Claude Code, the entry `lba` of "MCP client entry" exists already, so remove it first with `claude mcp remove --scope user lba`, then add it again with `claude mcp add --scope user lba -- "$PWD/lba" mcp --screenshots` (inferred from the form of the command in "MCP client entry", and that `add` refuses a name that exists is from general knowledge, unverified). A running `lba mcp` keeps its values, so start a new client session after a change.

## Stop and Resume

Stop ends all agent calls in this browser at once, for every client (spec 17.3, Stop). The menu item and the shortcut work with the side panel closed. Three controls stop the agent:

- The button "Stop agent" in the side panel. Click the LBA icon in the toolbar to open the panel.
- The item "Stop agent" in the menu of the LBA toolbar icon. Right-click the pinned icon to open the menu (from general knowledge).
- The shortcut of the command `stop-agent`. The manifest suggests Control+Shift+S on macOS (`MacCtrl+Shift+S`) and Alt+Shift+S on other systems. In the investigation of spec 17.3, Chrome 157.0.8103.79 gave the command the key `⌃⇧S` on a scratch profile (item I11).

While the agent is stopped:

- The toolbar badge shows `STOP` on red.
- Each tool call returns `stopped`. `browser_status` and `tab_list` still answer, and `browser_status` has `stopped: true` in `result`.
- The side panel shows "The agent is stopped." and the button "Resume agent". The menu item reads "Resume agent".

To resume, click "Resume agent" in the side panel or in the menu of the toolbar icon. The shortcut only stops. The next call attaches the debugger again.

The panel shows the key of the shortcut. With no key, it shows "Shortcut: none" and the text "The stop shortcut has no key. Set one in chrome://extensions/shortcuts." Chrome gives no key when another extension already has the suggested key (from general knowledge; row UC40 of gate G2 of M2.1 checks it). To set a key, open `chrome://extensions/shortcuts`, find Local Browser Agent, and give a key to "Stop agent" (from general knowledge). The panel reads the key again each time that it opens.

## Faults of the M2.1 tools

Each failure has a `fix` text. Follow it. M2.1 returns codes that M1 did not return, such as `stale_ref`, `covered`, `dialog_open`, and `use_type_secret`. The client follows their `fix` text. Two of these codes need the person at this computer:

- `site_not_allowed`: `act` was called on a page that is not a local test page. The loopback guard of M2.1 lets `act` run only when the top page and the frame of the target are on `localhost`, `127.0.0.1`, or `[::1]`, on any port (spec 17.3, Guard). The message is "act works only on local test pages in M2.1.", and the fix is "M2.1 acts only on local test pages." To fix it, use a page of the test server `test/server` on a loopback host (`test/README.md` lists the pages). The read tools work on every site. M2.2 removes the guard.
- `stopped`: the person stopped the agent. The message is "The user stopped the agent.", and the fix is "The user stopped the agent. Wait until the user resumes it in the side panel." To fix it, click "Resume agent" in the side panel or in the menu of the toolbar icon (see "Stop and Resume").

## After a new build

Do these steps after each `make build` of a new version, for example the first build of M2.1 on a computer that ran M1:

1. Open `chrome://extensions` in each profile that has the extension, and click Reload on the card of Local Browser Agent. Chrome then runs the new `extension/dist/`.
2. Restart Chrome, as in "Restart Chrome". Chrome then starts the native host from the new `lba`.
3. Start a new session of each MCP client. The client then starts the new `lba mcp`.

The protocol version of M2.1 is 2, and that of M1 is 1. The daemon `lba mcp` checks the version of the native host and of the extension, and the extension checks the version of the daemon. Until all three have the new build, each tool call returns `protocol_mismatch`, and the message has both numbers (spec section 17.1, Protocol mismatch). Follow its `fix` text. A new `make build` in this folder keeps the path of `lba`, so it needs no new `./lba register`.

## After a move, or to remove LBA

The extension ID stays the same after a move, because it comes from the `key` field. The path of the program does not. After you move this folder or the program:

1. Run `./lba register` again from the new place.
2. Do "Load unpacked" again in each profile. Chrome keeps the old folder path (from general knowledge).
3. Change the path in the MCP client entry. For Claude Code, run `claude mcp remove --scope user lba`, then the `claude mcp add` command of "MCP client entry" from the new place.
4. Restart Chrome.

To remove the registration:

```sh
./lba unregister
```

It prints `removed <file>`, or `not registered: <file>` if there is no file.

This removes only the registration. A client with an entry still starts `lba mcp`, so also remove the client entry (`claude mcp remove --scope user lba` for Claude Code). Then remove the extension in `chrome://extensions` in each profile.
