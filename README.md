# Local Browser Agent (LBA)

LBA is an MCP server that lets an MCP client on your Mac drive your real, signed-in Google Chrome. It is the hands, not the brain: LBA has no model and no agent loop. Your MCP client, such as Claude Code or Hermes, brings the model, and LBA gives it the tools to open tabs, read pages, and act on them, in a tab group of its own.

This README is for LBA 0.5.0, the first release. It is for macOS on Apple silicon and for Google Chrome only.

## Before you install

You need:

- A Mac with Apple silicon (arm64).
- macOS 26 or later.
- Google Chrome in the Applications folder.

[docs/user/SUPPORT.md](docs/user/SUPPORT.md) has the versions that this release was tested on, the minimum versions, and what is not supported.

The agent acts in your signed-in browser, with your accounts. LBA asks you before the agent uses a site, before a purchase or a sign-up, and before a download, and it has more protections. The protections lower the risk, and they do not remove it. [docs/user/LIMITS.md](docs/user/LIMITS.md) has what LBA does not protect, and [docs/user/SECURITY.md](docs/user/SECURITY.md) has its threat model.

## Quick start

Do the six steps in order. The program comes before the extension, so that the extension finds the program at its first start. You also need an MCP client, such as Claude Code or Hermes.

### 1. Install the program

Run this command in Terminal:

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/latest/download/install.sh | sh
```

The script checks that this Mac has Apple silicon, macOS 26 or later, and Google Chrome in `/Applications`. It gets the program archive and its checksum file from the same release, and it checks the SHA-256 of the archive. Then it puts the program at `~/.local/bin/lba`, and it runs `lba register`, which writes the file that lets Chrome start the program. The script runs as your user and asks for no administrator password, and it changes no file of your shell. When a check fails, the script says why, ends with the line "The install stopped. Nothing changed.", and changes nothing.

To read the script before it runs, use these three commands in place of the one above. In `less`, press `q` to quit.

```sh
curl -fsSLO https://github.com/cleotev/browser_agent/releases/latest/download/install.sh
less install.sh
sh install.sh
```

To build the program from source with Go 1.27, in place of the script, run these two commands. `go install` puts the program in `$(go env GOPATH)/bin`. When you set the variable `GOBIN`, it puts the program in that folder: then run `"$(go env GOBIN)/lba" register` in place of the second command. In the steps below, use the path of your program where they have `~/.local/bin/lba`.

```sh
go install github.com/cleotev/browser_agent/cmd/lba@v0.5.0
"$(go env GOPATH)/bin/lba" register
```

You see: lines like these, with your user name in place of `<you>`. The last two lines show only when the folder `~/.local/bin` is not on your PATH.

```text
Get lba-0.5.0-darwin-arm64.tar.gz from https://github.com/cleotev/browser_agent/releases/download/v0.5.0
registered /Users/<you>/.local/bin/lba in /Users/<you>/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json

Installed: lba 0.5.0
Program:   /Users/<you>/.local/bin/lba

Next steps:
  1. Install the LBA extension in Google Chrome.
  2. Add LBA to your MCP client. The command of the entry is: /Users/<you>/.local/bin/lba mcp
The quick start has both steps: https://github.com/cleotev/browser_agent#quick-start

The folder /Users/<you>/.local/bin is not on your PATH. To add it for zsh, run this line:
  echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zprofile
```

### 2. Put lba on your PATH

When the install command printed the line for your PATH, run that line. It is the line for zsh, the shell of Terminal:

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zprofile
```

Open a new Terminal window. Then check the program:

```sh
lba version
```

With another shell, add the folder `~/.local/bin` to the PATH in the way of that shell, or use the full path `~/.local/bin/lba` in each command.

You see: the first line of the output is the name and the version of the program:

```text
lba 0.5.0
```

### 3. Install the extension

The extension comes as a zip file in the release. Get it, and unpack it into the folder `lba-extension` of your home folder:

```sh
curl -fsSLO https://github.com/cleotev/browser_agent/releases/download/v0.5.0/lba-extension-0.5.0.zip
unzip lba-extension-0.5.0.zip -d ~/lba-extension
```

Then load the folder in Chrome:

1. Open `chrome://extensions` in Chrome.
2. Turn on "Developer mode", at the top right of the page.
3. Click "Load unpacked".
4. Choose the folder `lba-extension` of your home folder, and click "Select". In that window, Command+Shift+H opens your home folder.
5. Compare the ID on the card of Local Browser Agent with `agmbedgicndepfbaimjnlidgbflgijio`. If the two are not the same, stop, and see [Get help or report a fault](#get-help-or-report-a-fault).

Chrome loads the extension from this folder, so keep the folder `~/lba-extension` where it is. Keep "Developer mode" on too: Chrome turns off an extension from a folder while "Developer mode" is off (from general knowledge of Chrome).

Then pin the LBA icon to the toolbar, and open the side panel:

1. Click the Extensions icon (the puzzle piece) in the Chrome toolbar.
2. Find Local Browser Agent. When the LBA icon is in the toolbar already, skip this item: Chrome can pin a new extension by itself, and a click on the pin icon then unpins it. Else click its pin icon. In the test run of LBA with Chrome 159 on 2026-12-10, Chrome pinned the icon by itself.
3. Click the LBA icon in the toolbar. The side panel of LBA opens.

Then check the install:

```sh
lba doctor
```

You see: the side panel shows "No client is connected.", and it shows no block "LBA program". `lba doctor` prints one line for each check, and no line starts with `fault`. A line that starts with `ok` or `note` is no fault. When a line starts with `fault`, do what the `fix:` line under it says, then run `lba doctor` again. A line `fault profiles` with the text "macOS refuses the read" means that macOS does not let Terminal read the profile list of Chrome: step 5 has the fix, under "macOS does not let LBA read the profile list".

### 4. Add LBA to your MCP client

The entry of each client below has the server name `lba`. Keep that name: the client shows each LBA tool with the prefix `mcp__lba__`. The client starts `lba mcp` itself, so the entry holds the full path of the program.

#### Claude Code

```sh
claude mcp add --scope user lba -- "$HOME/.local/bin/lba" mcp
claude mcp list
```

With `--scope user`, the entry holds for each of your projects. In a session, the command `/mcp` shows the server `lba` and its tools. This form ran with Claude Code 2.1.333 on 2026-12-02, with the path of a build of LBA in place of `$HOME/.local/bin/lba`.

#### Hermes

Add these lines to the file `~/.hermes/config.yaml`, with your user name in place of `<you>`. When the file has the key `mcp_servers` already, add only the part from `lba:` under it.

```yaml
mcp_servers:
  lba:
    command: /Users/<you>/.local/bin/lba
    args: ["mcp", "--client-name", "hermes"]
```

`command` is the full path of the program, with no `~` and no variable. This command prints that path:

```sh
echo "$HOME/.local/bin/lba"
```

Then check the entry:

```sh
hermes mcp test lba
```

In a running session of Hermes, `/reload mcp` reads the entry again. To give a chat the LBA tools, start it with `hermes chat -t lba`. `--client-name hermes` sets the name that the tab group and the prompts show. This form ran with Hermes `ae2a81c` on 2026-12-01.

Hermes has two limits, from the test runs of LBA with Hermes `ae2a81c` on 2026-12-02. The part [The default tools and the limits of a client](docs/user/LIMITS.md#the-default-tools-and-the-limits-of-a-client) of LIMITS.md has them too.

- After 3 error results in a row from one server, Hermes answers each call to that server itself for about 60 seconds. So a call does not reach LBA in that time.
- With the default tool mode of Hermes, a model can send the key `args` in place of `arguments`. Hermes then calls the tool with no argument, or it refuses the call and does not name the key.

#### Another MCP client

Add a stdio server with the name `lba`, the command `/Users/<you>/.local/bin/lba` (the full path of the program), and the one argument `mcp`. Many clients use this form. Read the documents of your client.

```json
{"mcpServers": {"lba": {"command": "/Users/<you>/.local/bin/lba", "args": ["mcp"]}}}
```

To set the name that the tab group and the prompts show, add the flag `--client-name` with a name to the arguments, as `"args": ["mcp", "--client-name", "myclient"]`.

You see: `claude mcp list` has a line for `lba`, and `hermes mcp test lba` lists the tools of LBA.

### 5. Make the first call

Keep Chrome open, with the profile in which you loaded the extension.

1. Start a new session of your MCP client. For Claude Code, run `claude` in Terminal.
2. Ask the client: "Call the tool browser_status of the server lba." In the client, an LBA tool has the prefix of the server name, as `mcp__lba__browser_status`. When the client asks if it may use the tool, allow it.
3. Ask the client: "Open https://example.com in a new tab, and read the page." Answer the prompts of LBA as the list below says.

You see: the result of `browser_status` has `lba_version` and `host_version` with the version of the program, `0.5.0`, and `extension_version` with the version of the extension. Then LBA shows these, and you answer:

- **The bind prompt.** When the client starts Chrome with `browser_launch`, LBA asks "Record this browser as \<label> (\<profile folder>) for \<client>?", with the line "This records a name. It does not start or stop the agent." Click "Confirm": it gives this Chrome profile a name for the agent. "Decline" stops no tool.
- **The tab group.** The agent works in a tab group with the title "agent · \<client>", where \<client> is the name of your MCP client. It does not read or change a tab outside its group.
- **The site prompt.** Before the agent reads or changes a page of a site, LBA asks "Allow \<client> to use \<site>?", with the buttons "Allow once", "Allow for this session", "Always allow", and "Decline". For a site that you want the agent to use now, click "Allow for this session". The answer holds until Chrome quits, until the last window of the profile closes, or until the extension reloads or updates. "Always allow" keeps the answer in the Chrome profile. A saved answer holds for each MCP client on this computer.
- **The debugger bar.** While the agent works in a tab, Chrome shows the bar `"Local Browser Agent" started debugging this browser`. Do not press "Cancel" on it while the agent works. On a new Chrome profile, the bar "Continue where you left off" can come first and hold the debugger bar back: close that bar with its close button. The part [The bar "Continue where you left off" holds the debugger bar back](docs/user/FAULTS.md#the-bar-continue-where-you-left-off-holds-the-debugger-bar-back) of FAULTS.md has more.
- **The other prompts.** Before a purchase or a sign-up, LBA asks with "Allow" and "Decline". A download stays paused, with "Allow download" and "Decline". [docs/user/GUIDE.md](docs/user/GUIDE.md) has each prompt.
- **macOS does not let LBA read the profile list.** The side panel can say "macOS does not let LBA read the profile list of Chrome.", and `browser_launch` can tell the client "macOS refused the read of the Chrome profile data". Then open System Settings > Privacy & Security > Full Disk Access, turn on the app that starts your MCP client (for example Terminal), quit that app and open it again, and start the client again. In the test runs of LBA, macOS 27.0.1 refused this read to a Terminal with no Full Disk Access, and macOS 26.6.2 allowed it. The part [macOS does not let LBA read the profile list](docs/user/FAULTS.md#macos-does-not-let-lba-read-the-profile-list) of FAULTS.md has more.

A prompt shows in the side panel, or in a small extension window when the side panel is closed. The call of the agent waits until you answer.

### 6. If a step fails

Run:

```sh
lba doctor
```

It prints one line for each check. A line starts with `ok`, `note`, or `fault`, then the name of the check. Under each `fault` line, a line `fix:` gives the step to take. [docs/user/FAULTS.md](docs/user/FAULTS.md) is the fault guide: each fault, its cause, and its fix.

You see: one `fault` line with its `fix:` line for each fault, and at the end the line "The fault guide has more steps: https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md". With no fault, no line starts with `fault`.

## Stop the agent

Stop ends all agent calls in this browser at once, for every client. Three controls stop the agent:

1. The button "Stop agent" in the side panel.
2. The item "Stop agent" in the menu of the LBA toolbar icon. Right-click the icon to open the menu.
3. The keyboard shortcut. The extension suggests Control+Shift+S on macOS. The page `chrome://extensions/shortcuts` shows the key and can change it.

The second and the third control work with the side panel closed. To go on, click "Resume agent" in the side panel or in the menu of the icon. The part [Stop and Resume](docs/user/GUIDE.md#stop-and-resume) of GUIDE.md has more.

## Upgrade

An upgrade has two steps, the program and the extension. Do them in this order: the install command, the new zip of the extension in place of the folder `~/lba-extension`, the reload of the extension, and then a new start of Chrome and of your MCP client.

#### 1. The program

Run the install command again. It replaces the program at `~/.local/bin/lba`, and it runs `lba register` again.

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/latest/download/install.sh | sh
```

After the line `Program:`, the script prints the line `Before:` with the version that was there, and these two lines:

```text
This was an upgrade. Start your MCP client again to use the new program.
Chrome uses the new program after you quit Chrome and start it again.
```

#### 2. The extension

Chrome does not update a copy of the extension from the release zip. Do these three steps:

1. Get the new zip.
2. Put it in place of the folder `~/lba-extension`. Remove the old folder first, because `unzip` asks a question for each file that exists.
3. Open `chrome://extensions`, and press the reload control (the round arrow) on the card of Local Browser Agent. The reload ends a Stop and each answer "Allow for this session".

The commands of the first two steps:

```sh
curl -fsSLO https://github.com/cleotev/browser_agent/releases/download/v0.5.0/lba-extension-0.5.0.zip
rm -r ~/lba-extension
unzip lba-extension-0.5.0.zip -d ~/lba-extension
```

After both steps, quit Chrome and start it again, so that Chrome starts the new program. Then start a new session of your MCP client, so that the client starts the new program too.

When the program and the extension come from two releases that do not work together, the side panel says so in the block "LBA program". The parts [The LBA program is older than this extension](docs/user/FAULTS.md#the-lba-program-is-older-than-this-extension) and [This extension is older than the LBA program](docs/user/FAULTS.md#this-extension-is-older-than-the-lba-program) of FAULTS.md have the steps.

#### 3. One given release

To install one given release, put its version in place of `<version>`, for example `0.5.0`:

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/download/v<version>/install.sh | sh
```

Then use the extension zip of the same release. The page of each release, at https://github.com/cleotev/browser_agent/releases, has its zip.

#### 4. News of a version

LBA never looks for a new version. You learn of one in two ways:

- Watch the releases of the repository `cleotev/browser_agent` on GitHub.
- Compare line 1 of `lba version` with the version of the extension, which `lba doctor` prints in its line `ok extension`. When the two are not the same, `lba doctor` also prints the line `note extension: the extension is <version> and the program is <version>`.

[CHANGELOG.md](CHANGELOG.md) says what each release changes.

## Remove LBA

Close each MCP client that uses LBA. Then run:

```sh
lba uninstall
```

It removes the registration of the program in Chrome, the socket folder, and the pairing files. It asks before it removes the audit log and the recordings. Then it prints the parts that stay: the extension, the entry in each MCP client, the program file, your config folder, and the policy file of an organization. [docs/user/UNINSTALL.md](docs/user/UNINSTALL.md) has the step for each part that stays.

## Get help or report a fault

First run `lba doctor`, and read the fault guide [docs/user/FAULTS.md](docs/user/FAULTS.md).

When that does not solve the fault, report it at https://github.com/cleotev/browser_agent/issues. The part [Still not solved](docs/user/FAULTS.md#still-not-solved) of the fault guide says what a report holds.

A security problem does not go to that address. [SECURITY.md](SECURITY.md) says how to report it.

## Documents

- [docs/user/GUIDE.md](docs/user/GUIDE.md): what you see while the agent works, and how you use each safety feature.
- [docs/user/REFERENCE.md](docs/user/REFERENCE.md): each command, each tool, each config key, and each error code.
- [docs/user/FAULTS.md](docs/user/FAULTS.md): what you do when something fails.
- [docs/user/UNINSTALL.md](docs/user/UNINSTALL.md): how you remove each part of LBA.
- [docs/user/LIMITS.md](docs/user/LIMITS.md): what LBA does not do, and the known limits.
- [docs/user/PRIVACY.md](docs/user/PRIVACY.md): what LBA keeps on this computer, and where.
- [docs/user/SECURITY.md](docs/user/SECURITY.md): what LBA protects against a hostile page, program, or MCP client, and what stays a limit.
- [docs/user/SUPPORT.md](docs/user/SUPPORT.md): the tested versions, the minimum versions, and what is not supported.
- [CHANGELOG.md](CHANGELOG.md): what each release changes.
- [docs/DEV_SETUP.md](docs/DEV_SETUP.md): the setup for a developer who builds LBA from this repository.
- [BROWSER_AGENT_SPEC.md](BROWSER_AGENT_SPEC.md): the design of LBA.

## License

Apache-2.0. The files [LICENSE](LICENSE) and [NOTICE](NOTICE) are in the root of this repository, in the program archive of each release, and in the extension zip of each release.
