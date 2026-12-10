# Developer setup

This guide is for a developer who builds LBA from this repository. A person who only uses LBA reads `README.md` and the files of `docs/user/`, and needs no step of this guide. These steps set up a development copy of the LBA extension in Chrome. The first release is macOS arm64 and Google Chrome only. They also register the program and add the MCP client entry. Do the sections in order, through "MCP client entry". The sections after it are for later use: the config file, the site permissions, the policy file, the secrets file, the handover, the page scripts, the recordings, the limits of M2.2 and of M4, Stop and Resume, the faults of the M2.2 and M4 tools, a new build, and a move or a removal.

## Extension ID

The ID is fixed, because `extension/manifest.json` holds the `key` field. It stays the same on each computer and in each folder.

Extension ID: `agmbedgicndepfbaimjnlidgbflgijio`

## Clone

From the release 0.5.0, development is in the private repository `cleotev/browser_agent-dev`, on the branch `m5`, so you need a GitHub account with access to it (plan AM37 of `docs/M5_PROJECT_PLAN.md`). The M5 issues merge into the branch `project/15`, `project/15` then goes into `m5`, and the work of milestone M-C stays on `m5`. On 2026-12-08 `m5` was still at `8ebb7a7`, the start of the board, so until `project/15` goes into `m5`, use `--branch project/15` in the command below. M2.2, M3, and M4 are merged into `main`. The public repository `cleotev/browser_agent` gets one commit for each release, and document commits. No branch of the private repository goes to the public repository, so the merge of `m5` into `main` is not the release path, and that merge stays with the person (plan D23 of M5). Before gate step PUB, the private repository still has the name `cleotev/browser_agent`: until PUB, use that name in the command below, and the folder is `browser_agent`.

```sh
git clone --branch m5 https://github.com/cleotev/browser_agent-dev.git
cd browser_agent-dev
```

`docs/RELEASE.md` has the steps of a release (plan AM54 of M5).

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

`make test` runs all the Go tests and the extension tests. During the work on one issue, use `make test-fast`, which runs only the unit tests of `internal/`, with and without the tag `lbatest`, and of the extension. `make test` then runs one time before a merge (spec 10.1, rule 5). The gate runs are not part of either target.

`make package` removes `extension/dist/`, builds, and writes the extension zip of a release, `release/lba-extension-<VERSION>.zip`, which git ignores (spec 17.6, **Extension package**).

## The extension key (one time, already done)

The key was made on 2026-11-04. The private key is at `~/.config/lba/extension-key.pem`, with mode 600, in a directory with mode 700. It is not in git, and it must stay out of git. There is no backup of this file. Do not copy it into the repository. `TestNoPrivateKeyTracked` fails if a key file is tracked.

A new clone does not make a key. The public part in `manifest.json` is sufficient to build and load the extension.

If the private key is lost, do not make a new key. The build, the load step, and the extension ID use only the public part in `manifest.json`, and no code in this repository reads the private file. So every step in this file still works. A packed `.crx` with this ID needs the private key (from general knowledge, unverified). M1 to M4 use "load unpacked", so they pack nothing. M5 also uses "load unpacked": `make package` makes a zip of the folder, and no `.crx` (plan AM65 and AM67 of M5).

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

Decision of 2026-12-06 (ruling P9 of the person, plan AM65 of M5): the submittal to the Chrome Web Store is waived for now, so a person who only uses LBA installs the extension from the release zip `lba-extension-<VERSION>.zip` with "load unpacked", as `README.md` says. The steps below for a developer do not change.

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

The command form comes from `claude mcp add --help` (verified 2026-11-05). Verified 2026-12-02 (gate step G-C of M3, `test/acceptance/M3.md`, section "Real profile", steps 6 and 7): this command, run in the folder of the build, added the entry, and `claude mcp list` showed `lba` as connected. A `claude -p` call of `browser_status` through the entry, after the profile pick, gave `paired: true`, and its audit line pair has `client` `claude-code` and `code` `ok`.

For a headless run with `lba` as the only MCP server, put the entry in a JSON file, pass the file with `--mcp-config` and `--strict-mcp-config`, and allow the LBA tools with `--allowedTools "mcp__lba__*"`:

```sh
claude -p "<prompt>" --mcp-config lba.mcp.json --strict-mcp-config \
  --allowedTools "mcp__lba__*" --tools "" --no-chrome
```

The file has the form `{"mcpServers": {"lba": {"command": "<full path>", "args": ["mcp"]}}}`.

- Verified 2026-12-01 (`test/acceptance/m3/spikes.md`, K2 and K3, Claude Code 2.1.333, step R1 of #384): with this form the model got the 13 LBA tools as `mcp__lba__<tool>`, and the call reached LBA. The spike command also had `--model`, `--output-format stream-json --verbose`, and `--no-session-persistence` (`spikes.md`, "The base command of R1").
- `--allowedTools "mcp__lba"` works too. With no `--allowedTools`, Claude Code denies the call, the model gets "Claude requested permissions to use mcp__lba__browser_status, but you haven't granted it yet.", and LBA gets no call (K3).
- `--tools ""` sends each LBA schema in the first model request (eager mode), and `--tools ToolSearch` defers the LBA tools behind the tool search (K10).
- In each spike and M3 run, the `command` of the file was a wrapper that keeps a copy of the output of `lba`: in the spikes the spike script `tee-lba.sh`, which adds `mcp` to the `args` (`spikes.md`, "The Phase V setup (VM)"), and in the M3 runs `test/acceptance/m3/clients/lba-tee.sh`, which runs `lba` with the `args` unchanged. A file whose `command` is `lba` itself is inferred from that form, and it is unverified.
- The spike command read stdin from `/dev/null`: with no stdin from a pipe, a `-p` run waits 3 seconds and warns on stderr (`spikes.md`, "The base command of R1"). Add `< /dev/null` to the command above when it runs with no pipe on stdin.
- The M3 templates are in `test/acceptance/m3/clients/claude/`: `client.json` (the command), `mcp.json` (the entry on a scratch Chrome), and `mcp-real.json` (the entry in the real profile).

To check the entry, start a new client session, open Chrome in one profile that has the extension, and ask the client to call `browser_status`. The result has a `browser` key (`name`, `label`, `os`, `host`, `profile`, `chrome_version`) and a `result` key (`paired`, `protocol_version`, `extension_version`, `lba_version`, `host_version`, `group`, `permissions`, `user_policy`, `organization_policy`, `user_policy_rules`, `user_policy_skipped`, `organization_policy_rules`, `organization_policy_skipped`, `user_policy_tools`, and `organization_policy_tools`), and `label` and `profile` are `null` for an unpaired browser. In M5, `protocol_version` is 5 (#480; it was 4 in M4), `lba_version` is the release version of the program, `host_version` is the `lba_version` of the native host of the link, or `null` when the host sent none, and `permissions` is `"site permissions"` (`internal/daemon/tool_status.go`). The section "Policy file" explains the eight policy keys. While the agent is stopped, `result` also has `stopped: true` (see "Stop and Resume"). An unpaired browser still runs the tools.

- `no_browser`: no connected browser. Check that Chrome is open in a profile that has the extension, and that you did "Register the program" and "Restart Chrome".
- `ambiguous_browser`: two connected browsers and no choice. Follow the `fix` text. With two unpaired browsers, it says to close the windows of the other profile.

Two actions bind a browser and set `paired` to `true`. One is a confirm of the prompt that `browser_launch` opens (spec section 17.1, Bind). The other is a profile pick in the side panel, which counts as the confirm (spec section 17.3, Profile pick, item 4):

1. Click the LBA icon in the toolbar to open the side panel.
2. In the block "This browser", click "Pick a profile". If a profile is already recorded, click "Change".
3. Select the profile of this browser, and type a label of 1 to 40 characters.
4. Click "Save".

`browser_status` then shows the label in `label`. A pick needs a running MCP client. With no client, the button is off, and the panel shows "Start an MCP client, then pick again."

On macOS a pick can fail with "LBA could not read the profile list." (verified 2026-12-02, gate step G-C of M3, `test/acceptance/M3.md`, section "Real profile", step 7). In that run macOS refused the daemon's read of `~/Library/Application Support/Google/Chrome/Local State` ("Operation not permitted"), because the terminal app that started the client had no Full Disk Access. The fix of that run: give the terminal app that starts the client Full Disk Access (System Settings, Privacy & Security, Full Disk Access; from general knowledge), start a new client session, and pick again. The empty list with no fix text is the M3 finding #465.

M2.2 has fourteen tools: the twelve of M2.1 (`browser_status`, `browser_launch`, `tab_open`, `tab_close`, `tab_list`, `navigate`, `page_text`, `read_page`, `find`, `act`, `wait_for`, and `screenshot`), and `hand_over` and `tab_add`. `act` also takes `action: type_secret` with `field` (see "Secrets file"), and `wait_for` takes `until: user_done` (see "Hand over"). `screenshot` is in the tool list only with screenshots on, and `browser_launch` only with `launch` on, which is the default (see "Config file"). So the default list has thirteen tools.

M4 adds the eight P1 tools (spec 17.5, Feature switches; plan D8, D17): `form_fill` (#403), `file_upload` (#404), `downloads_list` (#407), and `clipboard` (#416) are in the list by default. `console_read` (#405), `network_read` (#414), and `record_gif` (#415) are in it only with the config key `dev_tools` or the flag `--dev-tools`, and `eval_js` (#406) only with the config key `eval_js` (see "Config file" and "Page scripts"). `act` `key` also takes the copy, cut, and paste chords, `Meta` with `c`, `x`, or `v` (#419). So the default list of M4 has seventeen tools, and the list with each setting on has twenty-two (`TestMCPInitializeAndList` of `internal/daemon/mcp_lbatest_test.go`).

### Hermes

The config keys and the `-t` rule were first verified on the stand-in (`PROXY_TEST.md` section 9: Hermes docs 2026-10-27, runs 2026-10-28). The record of 2026-11-05: no Hermes run with real `lba` had happened, so `--client-name hermes` through Hermes was unverified, and the `args` list form below was inferred from the key names. Verified 2026-12-01 on `lba` with Hermes `ae2a81c` (`test/acceptance/m3/spikes.md`, H1, H2, and H3, step R1 of #384): the keys under `mcp_servers`, the `args` list form, the one-shot command below, and `--client-name`. Each M3 run used them through the template `test/acceptance/m3/clients/hermes/config.yaml`.

Stdio servers go under `mcp_servers` in `$HERMES_HOME/config.yaml`. The default is `~/.hermes/config.yaml`.

```yaml
mcp_servers:
  lba:
    command: /full/path/to/browser_agent/lba
    args: ["mcp", "--client-name", "hermes"]
```

Hermes `ae2a81c` sends `clientInfo` `{"name":"hermes-agent","version":"unknown"}` in `initialize` (verified 2026-12-01, H3). The version is `unknown` because that build came from an archive with no git data (H1). With no `--client-name`, the audit `client` is `hermes-agent`. With `--client-name hermes`, it is `hermes`, because the flag of `lba mcp` wins over `clientInfo` (spec section 17.1). Each M3 run passed `--client-name <cell>` with `args: ["mcp", "--client-name", "$cell"]` of the template, so the audit lines of a run name its cell. Gate step G-C passed `m3c-<cell>` (`config-real.yaml`).

- The `args` list form is verified: run 2 of H3 had `args: ["--client-name", "hermes"]` behind a spike wrapper that adds `mcp`, and each M3 run had `args: ["mcp", "--client-name", "<cell>"]` behind the wrapper `test/acceptance/m3/clients/lba-tee.sh`, which runs `lba` with the `args` unchanged. In each spike and M3 run, `command` was such a wrapper, and the `env` block held its variables. An entry whose `command` is `lba` itself, as above, is inferred from that form, and it is unverified.
- `command` must be a full path, because only the `env` block of the entry reaches the server process.
- `lba mcp` needs no `env` block, because it gets the home folder from the user record and not from `HOME` (code read, 2026-11-05). If you use `LBA_HOME`, put it in that block. `browser_launch` gives Chrome the same short environment plus `HOME` (code read, 2026-11-05). Whether Chrome runs well with it is unverified.
- Use the bare key in the `-t` list, for example `-t file,memory,lba`. On the stand-in, `mcp-shim` was rejected and the bare key worked. On 2026-11-05 the full `hermes` command line around `-t` was not recorded. A `-t` list with other toolsets beside `lba` has no M3 run, and it is unverified on `lba`.
- The one-shot command of M3 (verified 2026-12-01, H2): `hermes chat -Q -q "<prompt>" -t lba --format stream-json`. `-t lba` alone is accepted, and `--oneshot` is not needed. The spike added `--max-turns 6`. The command of the M3 template, `test/acceptance/m3/clients/hermes/client.json`, has no `--max-turns`.
- Leave the built-in `browser` toolset out of the `-t` list. On the stand-in it owned `browser_navigate`, `browser_click`, `browser_snapshot`, and `browser_type`, and Hermes drops an MCP tool whose name a built-in toolset owns. On 2026-11-05 it was unverified whether a built-in name matches `browser_status` or `browser_launch` (spec section 11). On Hermes `ae2a81c` the `browser` toolset owns `browser_exec`, `browser_cdp`, `browser_dialog`, and `browser_vault` (code read of `toolsets.py`, 2026-11-26, H5). Verified 2026-12-01 on Hermes `ae2a81c` (H5, and step R4 of #384, table "Tool names and tool size" of `test/acceptance/M3.md`): Hermes registers each MCP tool as `mcp__lba__<tool>`, so no LBA name matches a built-in name. Hermes dropped no LBA tool, and with `-t lba` the model got no built-in tool.
- If no server shows, run `hermes mcp test lba` first. The Hermes venv needs the `mcp` Python SDK. On `ae2a81c`, `hermes mcp test lba` listed the 13 LBA tools (verified 2026-12-01, H5).
- `/reload-mcp` reloads the entry (stand-in docs; no M3 run used it, so it is unverified on `lba`).

Hermes `ae2a81c` has two modes for the tool list (verified 2026-12-01, `test/acceptance/m3/spikes.md`, H6, and step R4 of #384, table "Tool names and tool size" of `test/acceptance/M3.md`):

- `deferred` is the default, with no `tools.tool_search` key. The first model request has 3 tools, `tool_search`, `tool_describe`, and `tool_call`, with 774 tokens in all. The LBA tools are names in a catalog in the description of `tool_search`. The model calls `tool_search`, then `tool_describe`, and then the LBA tool through `tool_call`.
- `eager` is `tools.tool_search.enabled: "off"`. The first model request has the 13 LBA tools as `mcp__lba__<tool>`, with 1,959 tokens. The M3 template adds the key from `eager.yaml`.

### Claude Code with a local model

Plan D16 of M3 planned the cell of Claude Code with the local model, `claude-qwen` in plan section 7.4, with the model `Qwen3.8-27B-MLX-4bit` of plan D14. By the ruling of the person of 2026-12-01 the local model is `Inkling-2-Mini-oQ4e-mtp` on oMLX, and the cell is `claude-inkling`.

- Result: possible (verified 2026-12-01, `test/acceptance/m3/spikes.md`, K12, step R1 of #384). Claude Code 2.1.333 against `POST /v1/messages` of oMLX 0.8.3 made one call of `browser_status` through LBA, in eager mode. The cell was not run with `Qwen3.8-27B-MLX-4bit`.
- In the gate steps of M3 (`test/acceptance/M3.md`, 2026-12-02): G-A, T8, 10 of 10 runs passed; G-B, T23, 17 of 23 tasks passed. G-C, T8 in the real profile, passed 5 of 5 (2026-12-02 and 2026-12-03, section "Real profile").
- The settings are the variables that `omlx launch claude` sets (K12): `ANTHROPIC_BASE_URL` (the address of oMLX, `http://127.0.0.1:8000` on the remote Mac), `ANTHROPIC_AUTH_TOKEN`, an empty `ANTHROPIC_API_KEY`, the model id in `ANTHROPIC_MODEL`, `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, and `CLAUDE_CODE_SUBAGENT_MODEL`, and the other variables that K12 lists. The run also had the flags `--disallowedTools LSP` and `--settings '{"useAutoModeDuringPlan":false}'` of the launcher.
- The run needs no login. K12 set `CLAUDE_CONFIG_DIR` to a new, empty folder. On the remote Mac the oMLX settings have `server.host: 127.0.0.1` and `auth.skip_api_key_verification: true`, and with both oMLX takes any key from the loopback bind (K12, code read and live), so `ANTHROPIC_AUTH_TOKEN` held a text that is no credential. An oMLX without that setting needs its key there (from general knowledge, unverified).
- The M3 template is the block `endpoints.omlx` of `test/acceptance/m3/clients/claude/client.json`.

## Config file

`lba mcp` reads the file `~/.config/lba/config` when it starts. With `LBA_HOME` set, the file is `$LBA_HOME/config`. `LBA_HOME` must be an absolute path. A missing file is normal. Each line is a key, `=`, and a value: `true`, `false`, an integer, or a double-quoted string. Blank lines and `#` comments are allowed. A bad line or an unknown key gives one warning on stderr, and the other lines still apply.

| Key | Flag of `lba mcp` | Default | Meaning |
|---|---|---|---|
| `screenshots` | `--screenshots` | `false` | `true` adds the tool `screenshot` to the tool list. |
| `dev_tools` | `--dev-tools` | `false` | `true` adds `console_read`, `network_read`, and `record_gif` to the tool list. |
| `eval_js` | none | `false` | `true` adds `eval_js` to the tool list. Each call also needs Page scripts on in the side panel (see "Page scripts"). |
| `quiet_ms` | `--quiet-ms` | `1500` | The limit, in ms, of the wait for a quiet page after `act`, `navigate`, and `wait_for`. 0 to 10,000. A larger value becomes 10,000, with a warning. |
| `launch` | none | `true` | `false` removes `browser_launch` from the tool list. |
| `profile` | `--profile` | no choice | A profile folder, such as `Default`. With a choice, only the browser whose pairing record has that folder counts (spec section 17.1, Browser choice). |
| `secrets_file` | none | empty | The secrets file of `act` `type_secret` (see "Secrets file"): a double-quoted absolute path, or one that starts with `~/`. Empty means `accounts.md` in the config folder. |

`eval_js` has no flag, because a flag in the MCP entry is a choice of the client, not of the person, so `lba mcp --eval-js` is an unknown flag (spec 17.5, Feature switches, item 2).

The order is: the `quiet_ms` of an `act` call, then the flag, then the file, then the default. For example, this line turns on screenshots for each new `lba mcp`:

```
screenshots = true
```

To turn on screenshots for one client only, put `--screenshots` after `mcp` in its entry. For Claude Code, the entry `lba` of "MCP client entry" exists already, so remove it first with `claude mcp remove --scope user lba`, then add it again with `claude mcp add --scope user lba -- "$PWD/lba" mcp --screenshots` (inferred from the form of the command in "MCP client entry", and that `add` refuses a name that exists is from general knowledge, unverified). A running `lba mcp` keeps its values, so start a new client session after a change. `--dev-tools` works the same way for the three tools of `dev_tools`.

## Site permissions

The agent reads or changes a page only on a site that you allow. A call asks for its site when the site has no saved answer (spec 17.4, Site permission, item 1; D19):

- `navigate` and `tab_open` with a `url` ask for the site of the target URL. `navigate` with `back` or `forward` asks for the site of the history entry.
- `act`, `read_page`, `page_text`, `find`, `screenshot`, and `wait_for` with `text`, `ref`, or `idle` ask for the top site of the tab.
- From M4, `form_fill`, `file_upload`, `console_read`, `network_read`, `eval_js`, `clipboard` (both ops), and `record_gif` with `op: start` also ask for the top site of the tab (`TOP_TOOLS` in `extension/src/checks/site.ts`; plan D12 of M4; spec 17.5, Rules for each P1 tool, item 1).
- These ask nothing: `browser_status`, `browser_launch`, `tab_list`, `tab_close`, `tab_open` with no `url`, `hand_over`, `tab_add`, and `wait_for` with `until: user_done`, and from M4 `downloads_list` and `record_gif` with `op: stop`.

The prompt shows in the side panel. With the panel closed, a small extension window opens and the badge shows `?` (spec section 6, item 1). The call waits until you answer, with no time limit (D9). Decision of 2026-12-04 (#464): in the extension window only the text scrolls, and the buttons of the shown prompt stay in view in an answer area below it, also in a zoomed window. The buttons Done and Clear of an alert scroll with the text (spec 17.4, Prompt page, item 7, and Recorded limits, item 14). The prompt has these lines:

- "Allow <client> to use <site>?" For a target in a frame of another site: "Allow <client> to use <frame site> in a frame of <top site>?"
- The path of the client program.
- "The agent can read this site and act on it in its own tabs. It asks again before a purchase, a sign-up, or a download."
- "A saved answer holds for every client on this computer." (R12)

A button takes no press for 500 ms after the prompt shows (R8), so a quick click cannot answer it by mistake.

The four choices (spec 17.4, Site permission, item 4; Grant and kept answer, item 6; R14):

| Choice | What it does |
|---|---|
| "Allow once" | Allows this call only. |
| "Allow for this session" | Allows the site until Chrome quits, the last window of the profile closes, or the extension reloads or updates. |
| "Always allow" | Allows the site. The answer is kept in the profile. |
| "Decline" | The agent gets `site_not_allowed`. The extension keeps the decline for 120 seconds, so the same call in that time gets the same refusal with no prompt. A decline is not saved as a site answer. |

To close the prompt window counts as "Decline" (spec 17.4, Teardown and failure, row "Open prompt"). All clients share the saved answers.

The site is the registered domain, so `a.github.io` and `b.github.io` are two sites. For an IP address, a name with one label such as `localhost`, and a name under `.localhost`, the site is the host and the port, so `localhost:8765` and `localhost:8080` are two sites. The scheme does not count (D20). An `act` on a target in a frame of another site asks for the top site and for the frame site, one prompt each. A read asks for the top site only (D22). `form_fill` and `file_upload` take each target as `act` does (`targetOf` in `extension/src/tools/act.ts`), so a field of `form_fill` or the `ref` of `file_upload` in a frame of another site also asks for the frame site.

The side panel has two blocks for the answers:

- "Sites" lists each saved answer as "<site> · always" or "<site> · this session", with a button "Remove". With none, it shows "No saved site." (D24).
- "Categories" has three lines: "Financial services", "Adult content", and "Pirated content". Each line shows one of these states:
  - "asks before each action", with the button "Allow"
  - "allowed", with the button "Ask again"
  - "blocked by you" or "blocked by your organization", with no button

A site in a category that is not allowed is in the mode "ask each action": each `act` on it asks (D70). Only the side panel can allow a category, because a file must not turn a prompt off. A block of the category in a policy file, yours or the organization's, wins over an allow (A14). Then each site of the category gives `site_blocked`. The built-in site lists of the categories are from general knowledge and unverified (`extension/src/categories.ts`).

Other prompts:

- A protected action asks also on an allowed site, with "Allow" and "Decline" (D27). It asks for a control whose name is a purchase or sign-up word, a form that asks for a new password or for card data, a sign-up or checkout address, a target that you declined before, a key when LBA cannot see which control gets it, a paste chord (`act` `key` with `Meta` and `v`), and each action on a tab in the mode "ask each action". A decline gives `protected_action_declined`. The prompt of a paste chord reads "<client> wants to press Meta+V on "<name>" on <site>.", with the reason "The clipboard can hold data from outside the browser." and "Source: built-in rule". Allow runs the paste one time. Decline returns `protected_action_declined` with the source `builtin`, and no key goes to the page (#419). This is the prompt Q7 of plan 8.2 of M4. With no name, it reads "<client> wants to press Meta+V on <site>." (spec 17.5, Copy, item 3).
- `file_upload` asks before each file, also on an allowed site (prompt Q5; spec 17.5, `file_upload`, item 6, and Copy, item 3; plan D25 of M4; #404). The prompt reads "<client> wants to upload <file name> to <site>.", then the path of the client program, then the file line "<path, with ~ for the home folder> · <size>", the reason "The file leaves this computer.", and "Source: built-in rule". The size reads as "42 bytes", "3.1 KB", or "12.4 MB", with 1 KB = 1,000 bytes and the decimal cut, not rounded. Allow sends this one file one time. Two files are two prompts. Decline returns `protected_action_declined` with the source `builtin`.
- `clipboard` with `op: read` asks each time (prompt Q6; spec 17.5, `clipboard` and the chords, item 2; #416). The prompt reads "<client> wants to read the clipboard on <site>.", with the reason "The clipboard can hold data from outside the browser." and "Source: built-in rule". It does not show the clipboard. Allow reads it one time. Decline returns `protected_action_declined` with the source `builtin`. `clipboard` with `op: write` has no prompt of its own, and it asks only for the site.
- On a tab in the mode "ask each action", `form_fill` asks one time for the whole fill, before its first field: "<client> wants to form_fill on <site>." (spec 17.5, Rules for each P1 tool, item 2; AM22 of M4). The reason line is the one of the mode: "A page in this tab may hold instructions for the agent. Click Clear in the alert to end that." for an injection, or "This site is in the category <category>. You can change this under Categories in the side panel." for a category, where <category> is "Financial services", "Adult content", or "Pirated content" (`extension/src/prompt_kinds_view.ts`, with the names in `CATEGORY_NAMES` of `extension/src/view_parts.ts`). No other protected rule matches a field of `form_fill`.
- A download of an agent tab stays paused, with "Allow download" and "Decline". The prompt says "The download is paused. A decline removes it." Decision of 2026-12-04 (#462): only a new download asks, one that is in progress when Chrome reports it and that started after the start of the extension worker. An item of the download history that Chrome reports again at its start gets no hold and no prompt (spec 17.4, Downloads, item 1).
- `tab_add` shows the tab picker, with "Add tab" and "Decline". The agent sees only the tab that you pick. A decline gives `declined`.

## Policy file

A policy file adds rules to the built-in rules of the extension. It can block a site or a category, ban a tool, add sites to a category, and add names, `autocomplete` values, and path segments that ask before an action. It only adds rules: it cannot turn off a site prompt or a protected-action prompt.

- Your file is `~/.config/lba/policy.md`, or `$LBA_HOME/policy.md` with `LBA_HOME` set. The file of the organization is `/Library/Application Support/lba/policy.md`. A missing file is normal.
- The daemon reads both files at its start only, so an edit counts from the next client session (spec section 6, item 3).

The file is Markdown (D43):

- A line `## <name>` starts a section. The case of the name and its runs of spaces do not count, so `## BLOCK` is `## Block`.
- A line that starts with `- ` (a dash and a space, at the start of the line) is an item. The spaces at the two ends of the item do not count.
- Each other line is ignored and is in no count, also `  - x` (indented), `-x`, `* x`, `# Block`, and `### Ask names`. A line `### ...` starts no section, so the items after it stay in the section above it.

| Section | Items |
|---|---|
| `## Block` | A host, which also covers its subdomains, with an optional port and an optional path prefix. |
| `## Ask names` | A control name that asks before a click, as the built-in purchase and sign-up words do. |
| `## Ask autocomplete` | An `autocomplete` value of a form field. |
| `## Ask paths` | One path segment, with no `/`. |
| `## Block categories` | `financial`, `adult`, or `piracy`. |
| `## Category financial`, `## Category adult`, `## Category piracy` | Sites to add to that category. |
| `## Block tools` | A tool name, in any case, such as `eval_js`. `docs/user/GUIDE.md`, "Block a tool", explains it. |

A sample:

```markdown
## Block
- tracker.example
- localhost:8080
- example.com/admin

## Ask names
- confirm booking

## Block categories
- piracy

## Category financial
- mybank.example
```

File checks (D44; spec 17.4, Policy files, items 5 and 6):

- Your file: you own it, and neither the file nor its folder has a group or other write bit. So the file modes 0600 and 0644 pass, and 0664 fails. The file can be a symbolic link. The checks are then on the file that it names, and the folder check is on the config folder.
- The file of the organization: root owns the file and its folder, neither has a group or other write bit, and the file is no symbolic link.
- A failed check, or a file that cannot be read, gives the status `unsafe`.

Limits (D44, A6; spec 17.4, Policy files, item 7):

- 2,000 items, 100 bytes for each item, and 1 MiB for the file. The bytes of an item count after the cut of a scheme and of the spaces at its two ends.
- The limits count each item of a known section, also an item that the reader leaves out. They do not count an item under an unknown section or before the first section.
- Over any limit, the whole file is `too_large` and gives no rule. One item of 101 bytes in a known section is enough.
- If the hello to the browser is still too large, the daemon drops your lists first, and your file shows `too_large` with the counts `_rules` and `_skipped` 0. It keeps its `_tools` count and its tool bans (see "The six counts").

`user_policy` and `organization_policy` each show `none` (no file), `ok`, `unsafe`, or `too_large`. Only `ok` gives rules (D44).

### Item forms that the reader takes

These are the forms of ruling R4 and of spec 17.4, Policy files, item 5, as the reader of #248 takes them.

- A `Block` item is a host with an optional port and an optional path prefix: `example.com`, `localhost:8080`, `example.com/admin`.
- An item of `Category <name>` is a host with an optional port, in the form of a site key: `mybank.example`, `localhost:8080`.
- In a `Block` or a `Category` item, the reader cuts `http://` or `https://`, in any case, from the start. It also cuts one `/` at the end of an item with no other path. So `https://Bank.Example/` is taken as `bank.example`.
- It makes the host lower case. The path of a `Block` item keeps its case: `Example.com/Admin` is the host `example.com` with the path `/Admin`.
- A host is a name, an IPv4 address, or an IPv6 address in brackets, such as `[::1]:8080`. A name has only letters, digits, `-`, `_`, and `.`, and it can end with one dot. A port is 1 to 65535.
- A path can hold percent escapes: `example.com/a%3Fb` is taken.
- The reader also makes `Ask autocomplete`, `Ask paths`, and `Block categories` items lower case. So `CC-Exp` is taken as `cc-exp`, and `Piracy` as `piracy`.
- An `Ask names` item is any text, kept as you wrote it.

### Item forms that the reader leaves out

- A wildcard, such as `*.example.com`. D43 allows none, and a `Block` item for a host also holds for its subdomains, so write `example.com`.
- A host that is not ASCII, such as `bücher.example`. Write its `xn--` form, `xn--bcher-kva.example`. The `domainToASCII` function of Node.js gave this form (verified 2026-11-24, Node.js 24.22.2).
- A host with another character, such as `a b.example` or `user@example.com`. A host with a leading dot or with `..`, such as `.example.com`. A port of 0, over 65535, or with a character that is not a digit.
- A scheme other than `http://` or `https://`, such as `ftp://example.com`. An item with no host, such as `/admin`.
- A `Block` path with a space, `*`, `?`, `#`, or a byte that is not ASCII, such as `example.com/search?q=x`. Write percent escapes in a path.
- A `Category` item with a path, such as `mybank.example/login`.
- Each item under a section with an unknown name, such as `## Blocked` for `## Block`, or `## Category shopping`. Each item before the first section.
- An empty item. An item that is not UTF-8, or that has a control character such as a tab.
- An `Ask autocomplete` item with a character other than `a` to `z`, `0` to `9`, and `-` after the lower case, such as `cc_exp`. An `Ask paths` item with a `/`, or with more than 100 bytes in lower case. A `Block categories` item other than the three names.

A left-out item gives no error. The status of the file stays `ok`, and the count `_skipped` has the item. The stderr of `lba mcp` names only the line numbers of the left-out items, never their text, for example `lba mcp: user policy: left out 4 items, at lines 3, 4, 14, 16`.

### The six counts

Beside `user_policy` and `organization_policy`, the result of `browser_status` has `user_policy_rules`, `user_policy_skipped`, `organization_policy_rules`, and `organization_policy_skipped` (spec 17.4, Policy files, item 8), and `user_policy_tools` and `organization_policy_tools` (spec 17.6, S15).

- `_rules` is the count of the items that the reader took. `_skipped` is the count of the items that it left out. A line that is no item is in neither count.
- `_tools` is the count of the tools that the section `## Block tools` of the file bans. A tool item is in no `_rules` count. An unknown tool name counts in `_skipped`, and so does `browser_status`, which cannot be banned. A name that comes two times counts one time. `docs/user/GUIDE.md`, "Block a tool", explains the section `## Block tools`.
- A file whose status is not `ok` at the read (`none`, `unsafe`, or `too_large`) gives no rule and no ban, and its counts `_rules`, `_skipped`, and `_tools` are 0.
- When the hello is still too large and the daemon drops the lists of a file (the limits above), the file shows `too_large` with `_rules` and `_skipped` 0, but it keeps its `_tools` count and its bans, because a ban does not travel in the hello (spec 17.6, S15; plan AM10 of M5).
- The audit `end` line of each `browser_status` call has the same eight values: the two statuses and the six counts. The audit log is `~/Library/Application Support/lba/audit.jsonl`.

For example, this file gives `user_policy_rules: 6` and `user_policy_skipped: 4`. The reader leaves out `*.example.com`, `a b.example`, `news`, and `other.example`.

```markdown
## Block
- example.com
- *.example.com
- a b.example
- localhost:8080
## Ask names
- confirm booking
## Ask autocomplete
- cc-exp
## Ask paths
- subscribe
## Block categories
- financial
- news
## Blocked
- other.example
```

### Check a rule after an edit

1. Start a new client session, because the daemon reads the file only at its start.
2. Let the agent call `browser_status`. Read `user_policy` and the counts of your file: the status must be `ok`, and `user_policy_skipped` must be 0. Else compare your items with the forms above.
3. Let the agent open a tab and `navigate` to one blocked site. Expect `site_blocked` with `source: user`, and the message "This site is blocked (source: user)." The block check comes before any request (spec 17.4, Policy files and block lists, item 9), and it comes before the site check (spec 17.4, Order of the checks), so no site prompt shows.

### The limit

The side panel shows no policy state. The status and the counts are only in `browser_status` and in its audit `end` line (spec 17.4, Recorded limits, item 1).

## Secrets file

`act` with `action: type_secret` types a value from this file into a field. The model never sees the value.

- The file is `secrets_file` of the config file, else `accounts.md` in the config folder: `~/.config/lba/accounts.md`, or `$LBA_HOME/accounts.md` (D47).
  - A leading `~/` in `secrets_file` is the home folder of your user record. A path that is still relative gives `secrets_unsafe`.
  - The daemon reads the file at each `type_secret` call, so an edit of the file counts at once. A change of `secrets_file` counts from the next client session.

A sample:

```markdown
# LBA accounts

## example.com
- **Username:** ada
- **Password:** (the secret)
```

The reader (spec 17.4, Secrets, items 4 and 17 (3)):

- A line `## <heading>` starts a section, and a line `- **<Key>:** <value>` in a section is an entry. Each other line is ignored, also an indented one.
- Key names compare with no case, so `field` `password` finds `Password`. The first entry of a key in a section wins. An empty value counts as no value.
- The heading is a host. The reader makes it lower case, and it cuts `http://` or `https://` and everything from the first `/`. A port stays, so a test page on `http://localhost:8765` needs the heading `## localhost:8765`.
- A heading matches a site when it equals the site key, or when it ends with a dot and the site key (D49). So `www.example.com` and `example.com` match the site `example.com`, and `notexample.com` does not.

The modes (D47; spec 17.4, Secrets, item 1):

- You own the file and its folder, and neither has a group or other bit. Use the mode 0700 for the folder and 0600 for the file. Else the call returns `secrets_unsafe` and reads nothing. A missing file gives `secret_not_found`.
- The daemon makes a missing config folder with the mode 0700, and it never changes an existing one.

```sh
chmod 700 ~/.config/lba
chmod 600 ~/.config/lba/accounts.md
```

The use (spec 17.4, Secrets):

- The agent calls `act` with `action: type_secret`, the `ref` of the field, and `field` set to the key name, for example `Password`.
- The daemon reads the value and sends it to the extension only. The result is the normal `act` result, with no value (D50).
- The extension types the value only when the top page and the frame of the field are on the site of the section (D49).
- Each site gets at most two password fills in one browser session. The third returns `secret_attempts` (D51).
- After a fill, `read_page` shows `***` for the field, and `screenshot` returns `secret_visible`, until the top frame navigates, the tab closes, the field is empty, or a full tree read of its frame finds the field gone (D52; ruling R7 (3)). A `back` or a `forward` does not end it: after such a history move of a tab that got a `type_secret`, each textbox value of the tab reads `***` and `screenshot` returns `secret_visible`, until the next navigation that is no history move (ruling R7 (4); spec 17.4, Secrets, items 11 and 12).

The two rules:

1. A section heading is a host in ASCII. For a host that is not ASCII, write the `xn--` form, such as `## xn--bcher-kva.example` for `bücher.example`, because a heading with another byte matches no site (R4, #258).
2. A key whose name has "password", in any case, goes only into a password field (an `<input type="password">`) or into a field that an earlier `type_secret` masked. Else the call returns `bad_args` with "A password key goes only into a password field.", and nothing is typed (R7 (1), #259; spec 17.4, Secrets, item 7).

## Hand over

Some steps need you, such as a CAPTCHA. LBA has no CAPTCHA solver.

- **The start.** A step goes to you when the CAPTCHA check finds a challenge after an `act` that changed the page, or after the load of a `navigate` or of a `tab_open` with a `url`. A step also goes to you when the agent calls `hand_over` with a `reason`. The tab is then yours: `act`, `navigate`, and `tab_close` return `user_has_control`, and the read tools still work (D57). In M4, `form_fill`, `file_upload`, `eval_js`, and `clipboard` also return `user_has_control`, and `console_read` and `network_read` still work (spec 17.5, Rules for each P1 tool, item 1). Decision of 2026-12-04 (#468): the CAPTCHA check also runs after each new full tree read of `read_page`, of `find`, and of `wait_for` with `until` `text`, `ref`, or `idle`, so a widget that renders after the load also starts a handover (spec 17.4, Hand over and CAPTCHA, item 6).
- **The alert.** It shows in the side panel with a button "Done". The tab comes to the front, and the badge shows `!`. The badge order is STOP, then `?`, then `!`, then ON (D59, D64). The texts:
  - "A CAPTCHA appeared on <host>. Solve it in the tab, then click Done."
  - "<client> asks you to do a step on <host>.", "Reason: <reason>", and "Do the step in the tab, then click Done."
- **With the side panel closed.** The alert shows in the extension window, which adds "You can close this window. The alert stays in the side panel until you click Done." A system notification with the title "LBA needs you" also shows (D59, D65). To close the window is not Done.
- **The end.** Click Done when the step is done. The tab is the agent's again, and the `wait_for` of the agent with `until: user_done` returns. A CAPTCHA handover also ends when two reads 1 second apart find no widget (D60). Stop ends a handover too (D61).
- **The notification.** The gate checks that the extension makes it. What macOS shows for it is outside the proof of the gate, so it is unverified (spec 17.4, Hand over and CAPTCHA, item 11).
- **The injection alert.** When a page may hold instructions for the agent, the alert says "A page on <host> may hold instructions for the agent.", shows the text that matched, and says "The agent now asks before each action on this tab. Click Clear to end that." It has a button "Clear" (D68). Only you can clear the mode, and it also ends when the tab closes.

## Page scripts

`eval_js` runs a script in the top document of an agent tab and returns its value. It needs two switches (spec 17.5, `eval_js`, item 1; plan D17 of M4; #406):

1. The config key `eval_js = true` puts the tool in the tool list (see "Config file"). The key has no flag.
2. The switch "Page scripts" of the side panel must be on. Else each call returns `script_off`, and no site prompt opens.

The block "Page scripts" is in the side panel, after "Categories" (board W of plan 8.2 of M4; spec 17.5, Copy, item 1):

- Off (W1, the default): the line "Page scripts · off" and the button "Turn on".
- On (W2): the line "Page scripts · on" and the button "Turn off".
- The help, in both states: "When this is on, a client with eval_js can run scripts in the pages of its tabs. It turns off at Stop and when Chrome quits."

The switch is one value for this browser, so it holds for each client that has the key on (the session key `page_scripts`, `extension/src/store.ts`). It turns off when you press "Turn off", at Stop (the button, the menu item, or the shortcut), when Chrome quits, and at a reload of the extension. The exit of a client, a restart of the extension worker, and a lost link to the native host keep it on (spec 17.5, End and failure rules; `extension/src/page_scripts.ts`). Resume does not turn it on again (`stopStep` and `resumeStep` in `extension/src/stop.ts`). A "Turn off" during a call that has not yet sent its script ends that call with `script_off`, and no script runs (spec 17.5, `eval_js`, item 1).

A script can read what the page holds, so `eval_js` returns `secret_visible` after a secret goes in through `type_secret` (of `act`, or of a secret field of `form_fill`; spec 17.5, `eval_js`, item 4):

- On the tab of the secret, until its top frame commits a navigation that is no `back` or `forward`, or the tab closes. This holds also after the field is gone from the page, because the page can keep the value (#544, decision of the person of 2026-12-04).
- On each other tab of the same client whose top site is the site of that tab, or whose page has no site (such as `about:blank`), while the rule of the item above holds for that tab (#548, 2026-12-04).

The fix is "A page script works again after the page changes." The audit log keeps no text of a script (spec 17.5, Rules for each P1 tool, item 10). "Limits of M4" has the cases that these rules do not cover.

## Recordings

With `dev_tools` on, `record_gif` records the steps of a task in one tab: `op: start` takes one frame, each later call on that tab takes one frame at its end, and `op: stop` takes the last frame and writes a GIF file (spec 17.5, `record_gif`; plan D26 and D27 of M4; #415). The result has `path`, `frames`, and `skipped`, and no image.

- The folder is `~/Library/Application Support/lba/recordings/`, beside the audit log (`RecordingsDir` under `StateDir` in `internal/paths/paths.go`). `LBA_HOME` does not move it.
- The daemon makes the folder with mode 0700, and it refuses a folder with another mode, with another owner, or that is a symbolic link (`paths.EnsureDir`). Then `stop` returns `cdp_error` with "LBA could not write the GIF file." and leaves no file.
- Each file is `<UTC time>-tab<id>.gif`, with mode 0600. A name that exists gets `-2`, `-3`, and so on, so LBA never writes over a file (`writeGIF` in `internal/daemon/tool_gif.go`).
- LBA deletes no recording (D27). Remove the files that you do not need.
- A frame is skipped, for example while `screenshot` would return `secret_visible`, while a dialog is open, or while the top site has no allowing answer. `skipped` counts the skipped frames (spec 17.5, `record_gif`, item 3, has each case).
- While a recording is on, the block of its client in the side panel has the row "Recording" with "Tab <id> · <n> frames" (spec 17.5, Copy, item 2).
- Stop, a tab close, the exit of the client, and a restart of the extension worker end a recording with no file. A `stop` then returns `not_recording`.

## Limits of M2.2

The limits for a person who uses LBA are in `docs/user/LIMITS.md`. These are recorded limits of M2.2, each with its ruling of plan section 8. Spec 17.4, Recorded limits, has more limits of the code. It also has the two items below on the date of the public suffix list snapshot (item 16; ruling R18; spec 17.4, Secrets, item 16) and on the memory of sent secret values for each daemon (item 17; ruling R7 (2); spec 17.4, Secrets, items 8 and 10).

- A tab that an agent tab opens: the extension checks its first URL against the block lists, and on a match it closes the tab. The first request of such a tab is not under the session rules, so a redirect of that first request can load a blocked site one time (R13). The redirect case is inferred from the rule, not tested live.
- A tab that an agent tab opens, and a `tab_add` tab, have no tree read at their load. So the sticky match and the CAPTCHA check have no first read for them (R13).
- A reload or an update of the extension leaves a held download paused with no prompt. End it on the downloads page of Chrome, `chrome://downloads` (the address is from general knowledge). Until M5 the extension is loaded unpacked, and a Reload on `chrome://extensions` (step 1 of "After a new build") is such a reload (R18). From M5 the extension of a release is loaded unpacked too, from the release zip, so the reload of an upgrade is such a reload (plan AM65 of M5).
- The same reload drops the masked nodes while a field can still hold its secret (R18). Then only the memory of the daemon that typed the value (values of 6 or more characters, R7 (2)) hides it in a result, and `screenshot` is not refused. This is inferred from the rules, not tested live.
- The snapshot of the public suffix list has a date: 2026-11-23 (`PSL_VERSION = "2026-11-23_11-59-57_UTC"` in `extension/src/psl_data.ts`). Refresh it at each milestone: fetch `public_suffix_list.dat` by hand from `https://publicsuffix.org/list/public_suffix_list.dat`, run `node extension/scripts/gen_psl.mjs <public_suffix_list.dat>`, and commit the new `psl_data.ts` and the new snapshot date in `NOTICE` (R18, #251). A suffix that is newer than the snapshot can make two sites of one host provider count as one site. That consequence is inferred from the site rule (D20), not tested live. M4 refreshed the snapshot (see "Limits of M4").
- The side panel shows no policy state (R4; see "Policy file", "The limit").
- The memory of sent secret values belongs to one daemon. A second client does not know a value that the first one typed, so its results do not get that value replaced. The masked node of the extension holds for each client (R7 (2), #258; spec 17.4, Secrets, items 8 and 10).

## Limits of M4

The limits for a person who uses LBA are in `docs/user/LIMITS.md`. These are recorded limits of M4 that a person meets. Spec 17.5, Recorded limits, holds the product limits of M4 in full. An item below with an item number comes from that list. The other items come from the plan or the records that the item names.

- `file_upload` refuses each path in a folder of keys, passwords, or LBA with `path_blocked` (see "Faults of the M2.2 and M4 tools"). It does not see a hard link to a file inside a refused folder, or a change of the file between the check of the daemon and the read of Chrome. A client with a shell can read these files with no LBA, so these limits give a page no new path (item 1; plan D22 of M4). A second name of the secrets file or of `accounts.md`, and a second name of a refused folder, such as the firmlink `/System/Volumes/Data/Users/<user>`, still get `path_blocked` (#404).
- `file_upload` works through the debugger only when the extension has the Chrome setting "Allow access to file URLs". An unpacked extension has it by default, so `file_upload` works with "load unpacked" until M5. A packed install needs the person to turn the setting on, and M5 handles that setting (plan section 2.7 of M4; `docs/M4_RESEARCH_NOTES.md`, item 10 of the Chrome APIs, from the Chrome source and docs, verified 2026-11-25). No run used a packed extension. M5 keeps "load unpacked" (plan AM65 and AM69 of M5), and `file_upload` returns `file_access_off` with a fix that names the setting when the setting is off (spec 17.6, S16; #496).
- A restart of the extension worker, also at a reload of the extension, ends the network list of each tab and each recording, with no file. The next `network_read` starts a new list and returns `listening: true`, and a `stop` returns `not_recording` (item 3; plan D20 and D38 of M4).
- The paste chord and `clipboard` use the system pasteboard of macOS, which you share with the agent (plan D35 of M4; INV J3 in spec 17.5, Investigation records). A `clipboard` `write`, a copy chord, or a cut chord replaces the text that you copied. After your allow, a paste chord puts the text that you copied into the page, and a `clipboard` `read` gives it to the agent.
- `clipboard` reads and writes text only. No gate row has clipboard data that is not text, such as an image or a file (item 2; plan section 2.7 of M4).
- Code that an `eval_js` script leaves in the page, such as a timer or a listener, runs on after its call. It can read the value of a later `type_secret` and keep it or send it out, and the `secret_visible` rule of "Page scripts" does not cover it. That rule also reads only the tabs of the set of the client, so a tab of the site that left the set, and a tab of another client, are not checked (item 7; #544, #548; from reasoning, not tested).
- A download of yours that the fallback signal of spec 17.4, Downloads, ties to an agent tab is in the `downloads_list` of that client (item 4).
- Done of a `hand_over` reads only the stored tree of the tab. So a CAPTCHA widget that showed after the last full tree read can start a second CAPTCHA handover on the solved widget, and you end it with a second Done (item 8; #468; from reasoning, not tested).
- In a tab that is not shown, `file_upload` on a control that stands for no single file input opens no file chooser. The call gets `bad_args` with the fix "The tab is not shown, so Chrome opened no file chooser. Ask the user to show the tab, or use hand_over." Show the tab, or do the step when the agent hands the tab over (item 9; #554).
- Spec 17.5, Recorded limits, has two more items: the time of the GIF encode, which the `stop` call waits for (item 5), and a step back of the system clock (item 6).
- The snapshot of the public suffix list has a new date: 2026-12-03 (`PSL_VERSION = "2026-12-03_12-11-11_UTC"` in `extension/src/psl_data.ts`; commit 2913d06 of #424; ruling R18 of M2.2, plan D42 of M4). `NOTICE` has the same date. The refresh steps are those of "Limits of M2.2".
- M5 refreshed the snapshot (2026-12-08, #490): `PSL_VERSION = "2026-12-08_20-45-04_UTC"`, from the upstream commit `46320cb23b6d1c992705ca025e47ff1ec3e2e3a5`. `NOTICE` and the line `Public suffix list snapshot:` of `docs/user/LIMITS.md` have the same date, and an extension test fails when that line differs from `psl_data.ts`.
- Open issues of the tests and of the harness, filed for the person and not fixed on 2026-12-04: #536 (the test `TestAuditM22StartLines` of `internal/daemon` is flaky: it fails when a random audit id holds `SMS`), #555 (the test `TestBindPickTwoDaemonsOneRecord` is flaky under load in `make test`), and #564 (`gaterun`: a wait for a control with `gone: true` passes when its scope is missing).

## Stop and Resume

Stop ends all agent calls in this browser at once, for every client (spec 17.3, Stop). The menu item and the shortcut work with the side panel closed.

Stop also closes each open prompt (the waiting call ends with `stopped`), cancels each held download, and ends each handover. The tab of a handover stays open. A download that starts while the agent is stopped is paused and cancelled with no prompt (D15, D61; spec 17.4, Downloads, item 9 (5)).

In M4, Stop also turns "Page scripts" off, discards each recording with no file, and ends the network list of each tab: Stop detaches each tab, and a detach turns `Network` off (spec 17.5, Whole milestone, item 3, and End and failure rules; plan D38 and AM11 of M4; `stopStep` in `extension/src/stop.ts`). Resume turns none of them on again. After Resume, `eval_js` returns `script_off` until you turn "Page scripts" on, `record_gif` `stop` returns `not_recording`, and the first `network_read` starts a new list and returns `listening: true` with no old request. The rows "Network" and "Recording" of the side panel are gone.

Three controls stop the agent:

- The button "Stop agent" in the side panel. Click the LBA icon in the toolbar to open the panel.
- The item "Stop agent" in the menu of the LBA toolbar icon. Right-click the pinned icon to open the menu (from general knowledge).
- The shortcut of the command `stop-agent`. The manifest suggests Control+Shift+S on macOS (`MacCtrl+Shift+S`) and Alt+Shift+S on other systems. In the investigation of spec 17.3, Chrome 157.0.8103.79 gave the command the key `⌃⇧S` on a scratch profile (item I11).

While the agent is stopped:

- The toolbar badge shows `STOP` on red.
- Each tool call returns `stopped`. `browser_status` and `tab_list` still answer, and `browser_status` has `stopped: true` in `result`.
- The side panel shows "The agent is stopped." and the button "Resume agent". The menu item reads "Resume agent".

To resume, click "Resume agent" in the side panel or in the menu of the toolbar icon. The shortcut only stops. The next call attaches the debugger again.

The panel shows the key of the shortcut. With no key, it shows "Shortcut: none" and the text "The stop shortcut has no key. Set one in chrome://extensions/shortcuts." Chrome gives no key when another extension already has the suggested key (from general knowledge; row UC40 of gate G2 of M2.1 checks it). To set a key, open `chrome://extensions/shortcuts`, find Local Browser Agent, and give a key to "Stop agent" (from general knowledge). The panel reads the key again each time that it opens.

## Faults of the M2.2 and M4 tools

Each failure has a `fix` text. Follow it. M2.1 added codes such as `stale_ref`, `covered`, and `dialog_open`, and the client follows their `fix` text. The codes below need the person at this computer, or an edit of a file of the person. Spec 17.4, Error codes, has each text of M2.2, and spec 17.5, Error codes, has each text of M4. The codes of M4 are at the end of this list.

- `site_not_allowed`: you declined the site prompt. The message is "The user did not allow this site.", and the fix is "Ask the user before you try this site again." If the site is right, answer the next prompt with an allow. For 120 seconds after a decline, the same call gets the same refusal with no prompt (R14).
- `site_blocked`: the site is on a block list. The message is "This site is blocked (source: <source>).", and the fix is "Do not open this site. Tell the user that it is blocked." With the source `user`, edit your `policy.md`, or its `## Block categories`, and start a new client session. The sources `builtin` (`passwords.google.com`, D42) and `organization` are not yours to change.
- `protected_action_declined`: you declined a protected action. The message is "The user declined this action (source: <source>).", and the fix is "Do not try this action again. Ask the user what to do." The source is the highest source of the rules that matched. If the action was right, allow it at the next prompt.
- `user_has_control`: the tab is in a handover. The message is "The user has control of this tab.", and the fix is "Call `wait_for` with `until: user_done`." Do the step in the tab, then click Done (see "Hand over").
- `declined`: you declined the tab picker of `tab_add`. The message is "The user picked no tab.", and the fix is "Ask the user before you call `tab_add` again." Pick a tab at the next `tab_add`.
- `secret_not_found`: the secrets file has no entry for this site and key. The file is missing, the section of the site has no such key or only an empty value, or no section has the key. The message is "The secrets of the user have no entry for this site and key.", and the fix is "Ask the user to add the entry. Do not ask for the value." Add `- **<Key>:** <value>` under the section of the site, with the modes of "Secrets file".
- `secrets_unsafe`: the file or its folder has a group or other bit or another owner, or `secrets_file` is relative. The message is "The secrets of the user are not protected.", and the fix is "Ask the user to fix the access mode of the secrets." Run the two `chmod` commands of "Secrets file", and give `secrets_file` an absolute path or one that starts with `~/`.
- `secret_site_mismatch` has two causes (R12):
  - The page is not on the site of the secret: a look-alike page, or a field in a frame of another site.
  - The secrets file has no section for this site, and another section has the key.

  The message is "The user has this secret for another site, not for this page.", and the fix is "Do not type it here. Tell the user. If this site is right, the user must add an entry for it." Check the address of the page first. If the site is right, add a section for it to the secrets file. The code also comes when the page left the site between the two steps of the call, and then nothing is typed (spec 17.4, Secrets, item 5).
- `secret_attempts`: two password fills were made on this site in this browser session. The message is "Two password fills were made on this site in this browser session.", and the fix is "Stop. Ask the user to sign in." Sign in yourself. The count ends when an "Allow for this session" answer ends: when Chrome quits, when the last window of the profile closes, or at a reload or an update of the extension (D51; spec 17.4, Site permission, item 4).
- `secret_visible`: a typed secret is on the page. The message is "A secret is visible on this page.", and the fix is "Use `read_page`. A screenshot works again after the page changes." For a copy or a cut chord (`act` `key` with `Meta` and `c` or `x`) on a secret, the fix is "Do not copy a secret. Use act with action type_secret to enter it.", and no key goes to the page (#419). For `eval_js`, the fix is "A page script works again after the page changes.", and no script runs (#544, #548; see "Page scripts"). There is nothing for you to fix.
- `use_type_secret`: `act` `type` into a password field. The message is "This is a password field.", and the fix is "Call `act` with `action: type_secret` and `field` set to the key name, for example `Password`." Check that the secrets file has that key.
- `bad_args` for a password key: the message is "A password key goes only into a password field.", and the fix is "Call `act` with `action: type_secret` on the `ref` of the password field." (R7). There is nothing for you to fix.
- `stopped`: the person stopped the agent. The message is "The user stopped the agent.", and the fix is "The user stopped the agent. Wait until the user resumes it in the side panel." To fix it, click "Resume agent" in the side panel or in the menu of the toolbar icon (see "Stop and Resume").
- `path_blocked` (M4, `file_upload`): the file is in a refused folder, or it is the secrets file or `accounts.md`. The message is "LBA does not upload files from this folder.", and the fix is "Choose a file outside the folders of keys, passwords, and LBA." The refused folders are `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.config/lba` and the config folder of LBA, `~/Library/Keychains`, the state folder of LBA, and the Chrome data folder `~/Library/Application Support/Google/Chrome` (spec 17.5, `file_upload`, item 3; plan D22 of M4). The daemon refuses the path before any request to the browser, so no prompt opens ("Limits of M4" has the two limits of the check). If the file holds no key and no password and must go, put a copy of it in another folder and give the agent that path.
- `script_off` (M4, `eval_js`): "Page scripts" is off. The message is "Page scripts are off.", and the fix is "The person can turn on Page scripts in the LBA side panel." The source is `user`. To let the script run, turn on "Page scripts" in the side panel (see "Page scripts"). Else there is nothing to fix.
- `not_recording` (M4, `record_gif` `stop`): the tab has no recording. The message is "No recording is on for this tab.", and the fix is "Call record_gif with op start." A Stop, a tab close, the exit of the client, or a restart of the extension worker ended the recording with no file (see "Recordings"). There is nothing for you to fix.
- `clipboard_denied` (M4, `clipboard`): Chrome did not give the clipboard. The message is "Chrome did not give the clipboard to the page.", and the fix is "Use hand_over so that the person can copy or paste." When the agent hands the tab over, do the copy or the paste in the tab, then click Done (see "Hand over").

## After a new build

`lba version` prints the version of the build, its commit, its protocol version, and its Go toolchain, one on each line (spec 17.6, S8):

```sh
./lba version
```

Do these steps after each `make build` of a new version, for example the first build of M2.2 on a computer that ran M2.1, or the first build of M4 on a computer that ran M3:

1. Open `chrome://extensions` in each profile that has the extension, and click Reload on the card of Local Browser Agent. Chrome then runs the new `extension/dist/`.

   M2.2 adds three permissions to the manifest: `downloads`, `declarativeNetRequest`, and `notifications`. What Chrome shows at the Reload of an unpacked extension with new permissions is unverified: no run shows it. The plan names the install warnings "Manage your downloads" and "Block content on any page" (plan D40, D45; from the plan, not from a run). A Reload also ends each "Allow for this session" answer and leaves a held download paused (see "Limits of M2.2").

   M4 adds two more permissions, `clipboardRead` and `offscreen`, for the read of `clipboard` through an offscreen document (#528, the answer of the person of 2026-12-04; `extension/manifest.json`). What Chrome shows at the Reload for them is unverified: no run shows it. A Reload of the M4 extension also turns "Page scripts" off and ends each recording and each network list (see "Page scripts" and "Limits of M4").
2. Restart Chrome, as in "Restart Chrome". Chrome then starts the native host from the new `lba`.
3. Start a new session of each MCP client. The client then starts the new `lba mcp`.

The protocol version of M5 is 5, that of M4 is 4, that of M2.2 is 3, that of M2.1 is 2, and that of M1 is 1. The daemon `lba mcp` checks the version of the native host and of the extension, and the extension checks the version of the daemon. Until all three have the new build, each tool call returns `protocol_mismatch`: the message has the release version and the protocol number of both sides, and the `fix` names the older side (spec section 17.1, Protocol mismatch). Follow its `fix` text. A new `make build` in this folder keeps the path of `lba`, so it needs no new `./lba register`.

## After a move, or to remove LBA

For a fault, run `./lba doctor` first. It only reads: it checks the platform, Chrome, the registration file, the extension in each profile, the folders of LBA, and the policy files, prints `ok`, `note`, or `fault` for each check with a `fix:` line under each fault, and exits 1 on a fault (spec 17.6, S9). `docs/user/FAULTS.md` has each fault.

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

This removes only the registration. A client with an entry still starts `lba mcp`, so also remove the client entry (`claude mcp remove --scope user lba` for Claude Code). Then remove the extension in `chrome://extensions` in each profile. The gate harness calls `./lba unregister`, so the mode stays (plan D8 of M5).

To remove LBA, run `./lba uninstall` (spec 17.6, S10). It removes the registration file, the socket folder, and the pairing files, asks before it removes the audit log and the recordings, and prints each part that stays: the extension, the entry of each MCP client, the program file, the config folder, and the policy file of an organization. While a client that uses LBA runs, it removes nothing and exits 1, and `--force` goes on. `--remove-logs` and `--keep-logs` answer the question in advance. `docs/user/UNINSTALL.md` has the step for each part that stays.
