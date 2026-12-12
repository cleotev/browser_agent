# Fault guide

This guide is for LBA (Local Browser Agent): the program `lba` and the LBA extension of Chrome. Find the text that the side panel of LBA or your MCP client shows, and go to its part. Each part says what the text means and what you do.

The side panel gives each command in its short form, such as `lba register`. The short form works when the folder `~/.local/bin` is on your PATH. So each part also gives the form with the full path, such as `~/.local/bin/lba register`, which works in each case. The part "The shell does not find lba" says how to put the folder on your PATH.

[REFERENCE.md](REFERENCE.md) has each command and each error code. [UNINSTALL.md](UNINSTALL.md) says how to remove LBA.

## Start here: lba doctor

Run this command in Terminal:

```sh
lba doctor
```

Or, with the full path:

```sh
~/.local/bin/lba doctor
```

`lba doctor` checks each part of the LBA install of your user account. It only reads: it starts no Chrome, writes no file, and makes no folder. It prints one line for each check, in this form:

```text
ok <check>: <text>
note <check>: <text>
fault <check>: <text>
  fix: <text>
```

A line starts with `ok`, `note`, or `fault`, then the name of the check and the text. A `note` is a fact that is no fault. A `fault` has a second line, `fix:`, with the step for you. After a run with a fault, the last line is `The fault guide has more steps: https://github.com/cleotev/browser_agent/blob/main/docs/user/FAULTS.md`, the address of this guide. The exit code is 0 with no fault, and 1 with one fault or more.

The checks, in the order of the output:

| Check | What it checks |
|---|---|
| `program` | The release version and the protocol version of this program, and its path. |
| `platform` | macOS 26 or later, on a Mac with Apple silicon. |
| `chrome` | Google Chrome in the folder `/Applications`, version 125 or later. |
| `registration` | The native messaging file `lba.host.json`, which tells Chrome where the program is. It must name a program that exists, name this program, and allow only the LBA extension. |
| `profiles` | The read of the profile list of Chrome, in the file `Local State`. |
| `extension` | For each Chrome profile, the version of the LBA extension, or "not installed". |
| `state folder` | The folder `~/Library/Application Support/lba`: a real folder of yours with the mode 0700. |
| `socket folder` | The folder `~/Library/Application Support/lba/sock`, as the state folder. |
| `socket path` | The length of a socket path: at most 103 bytes. |
| `config folder` | The folder `~/.config/lba`, with a note for each warning of the config file. |
| `secrets file` | The secrets file, if it exists: no other user may read it. |
| `user policy` | Your policy file `~/.config/lba/policy.md`, if it exists. |
| `organization policy` | The policy file of an organization, `/Library/Application Support/lba/policy.md`, if it exists. |

Do the `fix:` step of each fault, then run `lba doctor` again. The parts below have more steps for some faults. The part "`lba doctor`" of [REFERENCE.md](REFERENCE.md#lba-doctor) has each check in full.

## The side panel shows "LBA program"

The extension talks to the LBA program on this computer. The side panel shows the block "LBA program" when Chrome cannot use the program, or when the program and the extension come from two releases with different protocol versions.

In the first three states below, the block has the line "Chrome says: ..." with the reason that Chrome gives, the button "Try again", and the line "LBA tries again every 30 seconds." The extension tries to reach the program again every 30 seconds, and "Try again" tries at once. While a try runs, the button reads "Trying…". The block goes away when an MCP client connects.

In the last two states, the block has the rows "Extension" and "Program", with the release version of each. A try cannot end such a state, so these states have no button "Try again".

Each state has the link "Open the fault guide", which opens its part below.

### Chrome cannot find the LBA program

The block says "Chrome cannot find the LBA program." Below the step, the command, and the buttons, the block has the line "Chrome says: Specified native messaging host not found."

Chrome gives this text when it finds no usable native messaging file for LBA (a test run of LBA of 2026-12-07 on Chrome 158):

- LBA is not installed, or the native messaging file is absent.
- The file names a program that is not there, for example after you moved or removed the program.
- The file is no native messaging file, for example a file that is not JSON.

What you do:

1. If LBA is not installed, run the install command of the [quick start](../../README.md#quick-start):

   ```sh
   curl -fsSL https://github.com/cleotev/browser_agent/releases/latest/download/install.sh | sh
   ```

2. If LBA is installed, run this command in Terminal. It writes the native messaging file again, with the path of the program that you run:

   ```sh
   lba register
   ```

   Or, with the full path:

   ```sh
   ~/.local/bin/lba register
   ```

3. Click "Try again" in the side panel.

You do not need to start Chrome again. In a test run of LBA of 2026-12-07 on Chrome 158, the extension connected 28.6 seconds after `lba register`, at its next try of the 30 seconds, with no new start of Chrome.

### The LBA program does not accept this extension

The block says "The LBA program does not accept this extension." Below the step, the command, and the buttons, the block has the line "Chrome says: Access to the specified native messaging host is forbidden."

Chrome gives this text when the native messaging file allows another extension ID (a test run of LBA of 2026-12-07 on Chrome 158). The file can come from another version of LBA, or the extension is a copy with another ID. The LBA extension has the ID `agmbedgicndepfbaimjnlidgbflgijio`, which the page `chrome://extensions` shows on its card when "Developer mode" is on (from general knowledge of Chrome).

What you do:

1. Run this command in Terminal:

   ```sh
   lba register
   ```

   Or, with the full path:

   ```sh
   ~/.local/bin/lba register
   ```

2. Click "Try again" in the side panel.

If the card of the extension shows another ID, that copy is not the LBA extension of a release. Remove it, and load the extension from the release zip, as the quick start says.

### The LBA program stopped

The block says "The LBA program stopped." Chrome started the program, and the program could not run, or it ended. The line "Chrome says: ..." has the text of Chrome. In a test run of LBA of 2026-12-07 on Chrome 158, Chrome gave these texts:

- "Chrome says: Failed to start native messaging host." Chrome could not start the program, for example because the program file has no permission to run.
- "Chrome says: Native host has exited." The program ended, at once or later. For example, it ends at once when the folder `~/Library/Application Support/lba/sock` has a wrong mode.

Each other text of Chrome also shows this state.

What you do: run this command in Terminal. It finds the fault and gives the fix:

```sh
lba doctor
```

Or, with the full path:

```sh
~/.local/bin/lba doctor
```

Do the fix of each fault, then click "Try again" in the side panel. The parts below have more steps, such as "A folder of LBA has a wrong mode".

LBA keeps no log of the program that Chrome starts. So the output of `lba doctor` and the line "Chrome says: ..." are what a report of this fault can hold (see "Still not solved").

### The LBA program is older than this extension

The block says "The LBA program is older than this extension." The rows "Extension" and "Program" show the release version of each. The step of the block is "Run the LBA install command again. Then start your MCP client again."

What you do:

1. Run the install command again:

   ```sh
   curl -fsSL https://github.com/cleotev/browser_agent/releases/latest/download/install.sh | sh
   ```

2. Start your MCP client again.

A second run of the install command puts the new program in the place of the old one, and the next MCP client session runs the new program. The program that Chrome started stays old until you quit Chrome and start it again. In a test run of LBA of 2026-12-07 on Chrome 158, after a new program took the place of the old one, a new client session had the new version and worked through the program that Chrome had started before, and Chrome started that program again, from the new file, only at its next start. The install command prints the same after an upgrade: "Chrome uses the new program after you quit Chrome and start it again." So if a call then returns `protocol_mismatch` with the fix "Ask the user to quit Chrome and to start it again.", quit Chrome and start it again.

To install the program of one given release, for example the release of the version that the block shows as "Extension", run this command. `<version>` is the version of that release, such as `0.5.0`:

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/download/v<version>/install.sh | sh
```

### This extension is older than the LBA program

The block says "This extension is older than the LBA program." The rows "Extension" and "Program" show the release version of each. The step of the block is "Get the extension of the new LBA release and put it in place of the extension folder. Then press the reload control of LBA on the Extensions page." Its help line is "The reload ends a Stop and each answer "for this session"."

A copy from the release zip does not update. Get the new zip. Chrome never updates an extension that you loaded with "Load unpacked" (from the Chromium source).

The steps:

1. Get the zip of the new release.
2. Put its files in the place of the folder `~/lba-extension`.
3. Open the Extensions page, `chrome://extensions`, and press the reload control on the card of Local Browser Agent.

These are the commands of steps 1 and 2, from the part "Upgrade" of the [README](../../README.md#upgrade). `<version>` is the version of the new release, which the block shows as "Program", such as `0.5.0`:

```sh
curl -fsSLO https://github.com/cleotev/browser_agent/releases/download/v<version>/lba-extension-<version>.zip
rm -r ~/lba-extension
unzip lba-extension-<version>.zip -d ~/lba-extension
```

The reload ends a Stop and each answer "Allow for this session". The part "What ends when the extension updates or Chrome starts again" of [LIMITS.md](LIMITS.md#what-ends-when-the-extension-updates-or-chrome-starts-again) has the full list.

Or go back to the release of the program that has the version of the extension, which the block shows as "Extension". Run the install command of that release, where `<version>` is the version of the extension:

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/download/v<version>/install.sh | sh
```

Then start your MCP client again. The program that Chrome started stays at its version until you quit Chrome and start it again (see the part above), so quit Chrome and start it again too.

## The profile pick fails

The block "This browser" of the side panel has the button "Pick a profile", or "Change" when a profile is recorded. The pick needs the profile list of Chrome, which LBA reads from the file `Local State` of Chrome. A pick also needs a running MCP client.

### macOS does not let LBA read the profile list

The pick shows "macOS does not let LBA read the profile list of Chrome." and "Give Full Disk Access to the app that starts your MCP client, for example Terminal:", with the path "System Settings > Privacy & Security > Full Disk Access". The same cause makes a `browser_launch` call with no recorded profile return `launch_failed` with the message "macOS refused the read of the Chrome profile data" and the fix "Ask the user to give Full Disk Access to the app that starts the MCP client (System Settings, Privacy & Security, Full Disk Access), to quit that app and to open it again, and then to start the client again."

The cause: macOS refused the read of `Local State` to `lba mcp`, the program that your MCP client starts, because the app that starts the client has no Full Disk Access. In a test run of LBA of 2026-12-02 on macOS 27.0.1, macOS refused that read to a client that ran in a terminal app with no Full Disk Access. In a test run of LBA of 2026-12-07 on macOS 26.6.2, macOS refused nothing to a shell of Terminal with no Full Disk Access.

What you do:

1. Open System Settings > Privacy & Security > Full Disk Access.
2. Turn it on for the app that starts your MCP client, for example Terminal.
3. Quit that app, and open it again.
4. Start the MCP client again, and pick again.

`lba doctor` reads the same file with the access of the app that runs it, which is Terminal when you run it there:

```sh
lba doctor
```

Or, with the full path:

```sh
~/.local/bin/lba doctor
```

Its check `profiles` shows the fault `macOS refuses the read of <path>` when that app has no Full Disk Access. So a run in Terminal checks the access of Terminal only, and not the access of another app that starts your client.

The part "The Full Disk Access grant" of [UNINSTALL.md](UNINSTALL.md#the-full-disk-access-grant) says how to turn the access off when you remove LBA.

## The client gets an error

Each failure of a call has a `code`, a `message`, a `fix`, and a `source`. The client follows the `fix`, and many codes need no step of yours. The parts below are the codes that need you. The part "Error codes" of [REFERENCE.md](REFERENCE.md#error-codes) has each code.

### The extension is not connected: no_browser and extension_missing

`no_browser`, with the message `no browser connected`: no Chrome with the LBA extension is connected. When the client has the tool `browser_launch`, the fix is "Call browser_launch.", or `Call browser_launch with profile "<folder>".` when a profile folder is set, and the client starts Chrome. Else the fix is "Ask the user to start Chrome.", or `Ask the user to start Chrome with the profile "<folder>".`: start Google Chrome in a profile that has the LBA extension, the profile of that folder when the fix names one.

`extension_missing`, with the message `no extension connected from this profile`: `browser_launch` started Chrome, and no LBA extension connected from that profile in 15 seconds. The fix is "Ask the user to install the LBA extension in this Chrome profile and to run `lba register`."

The causes, and what you do for each:

- Chrome is open in a profile that has no LBA extension. Install the extension in that profile, as the quick start says, or use a profile that has it.
- The native messaging file is absent or wrong. Run `lba register`, or `~/.local/bin/lba register` with the full path. The side panel shows this fault in the block "LBA program" (see [The side panel shows "LBA program"](#the-side-panel-shows-lba-program)).
- "Developer mode" is off on the Extensions page. Chrome turns off an extension that you loaded with "Load unpacked" while "Developer mode" is off (from general knowledge of Chrome). Turn "Developer mode" on again on the page `chrome://extensions`.
- The folder `~/lba-extension` was moved or removed. Chrome cannot load the copy from the release zip without its folder: when Chrome starts while the folder is gone, the card leaves `chrome://extensions` (a test run of LBA of 2026-12-12 on Chrome 159). Put the folder back and load it again in Chrome with "Load unpacked", or get the zip again and load it, as the quick start says. `lba doctor`, or `~/.local/bin/lba doctor` with the full path, names a folder that is gone in its check `extension`: `<label> (<directory>), the folder of the extension is gone: <path>`.

### protocol_mismatch

`protocol_mismatch` comes when the LBA program and the LBA extension, or the LBA program and the native host, have different protocol versions. The daemon is the program `lba mcp` that your MCP client starts, and the native host is the program `lba` that Chrome starts. Each call returns this code until both sides have the same version. The message has this form:

```text
version mismatch: <side A> <release> (protocol <n>), <side B> <release> (protocol <m>)
```

The sides come in a fixed order: the extension, then the host, then the daemon. `<release>` is the release version of a side, or `unknown`, and `<n>` and `<m>` are the protocol versions. For example: `version mismatch: the extension 0.6.0 (protocol 6), the daemon 0.5.0 (protocol 5)`.

The fix names the older side, the side with the lower protocol version:

| Older side | Fix | What you do |
|---|---|---|
| The extension | "Ask the user to replace the LBA extension folder with the one of the new LBA release, and then to press the reload control of the LBA extension on the Extensions page of Chrome." | Do the steps of "This extension is older than the LBA program". |
| The daemon, against the extension | "Ask the user to run the LBA install command again, then to start the MCP client again." | Do the steps of "The LBA program is older than this extension". |
| The host | "Ask the user to quit Chrome and to start it again." | Quit Chrome and start it again, so that Chrome starts the new program. |
| The daemon, against the host | "Ask the user to start the MCP client again." | Start your MCP client again. |

After an upgrade of the program, the program that Chrome started stays old until Chrome starts again (see "The LBA program is older than this extension"). So after the install command, a call can still return the fix of an older host. Then quit Chrome and start it again.

The program `lba` and the LBA extension must come from the same release. To see the version of the program, run `lba version`, or `~/.local/bin/lba version` with the full path: its first line has the release version, and its third line the protocol version. To install the program of one given release, run this command, where `<version>` is the version of that release, such as `0.5.0`:

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/download/v<version>/install.sh | sh
```

### ambiguous_browser

`ambiguous_browser` comes when more than one Chrome profile with the LBA extension is connected, and the client made no choice. LBA never picks a browser in silence. The message names each browser: a recorded one as `"<label>" in profile "<folder>"`, and the others as `<n> unpaired`. A `browser_launch` with no profile also returns it, with the message `more than one profile paired: <browsers>`, when more than one profile is recorded.

What you do, one of these:

- Close the windows of the profile that the agent must not use.
- Record each profile with a label: in the side panel of each profile, in the block "This browser", click "Pick a profile", select the profile, type a label, and click "Save". The agent can then name the profile in `browser_launch`. The part "The profile of this browser" of [GUIDE.md](GUIDE.md#the-profile-of-this-browser) has the steps.
- Name the profile folder, such as `Default`, with the flag `--profile` in the entry of the MCP client, or with the key `profile` of the config file, and start a new client session. Only a browser that you recorded for that folder then counts.

### A refused site: site_not_allowed and site_blocked

`site_not_allowed`, with the source `user`: you declined the site prompt, or you closed its window. For 120 seconds after a decline, the same call gets the same refusal with no new prompt. If the agent may use the site, answer the next prompt with "Allow once", "Allow for this session", or "Always allow".

`site_blocked`, with the message `This site is blocked (source: <source>).`: a block list has the site. The source is `user`, `organization`, or `builtin`. With `user`, the rule is in your policy file `~/.config/lba/policy.md`, in the section `## Block` or `## Block categories`: take the item out, and start a new client session. A rule with the source `organization` or `builtin` is not yours to change.

### A tool is blocked: tool_blocked

`tool_blocked`: a policy file bans the tool in its section `## Block tools`. The message is "the tool <name> is blocked", and the fix is "Ask the user. A policy blocks this tool." The source names the file: `user` for your policy file `~/.config/lba/policy.md`, and `organization` for the policy file of an organization, `/Library/Application Support/lba/policy.md`. With `user`, take the tool out of the section, and start a new client session. A ban with the source `organization` is not yours to change. The part "Block a tool" of [GUIDE.md](GUIDE.md#block-a-tool) has the section.

### stopped

`stopped`, with the message `The user stopped the agent.`: you stopped the agent with "Stop agent". Each call returns this code until you resume, but `browser_status` and `tab_list`. When the agent may go on, click "Resume agent" in the side panel or in the menu of the LBA toolbar icon.

## The debugger bar

While LBA controls a tab, Chrome shows its debugger bar below the toolbar, with the text `"Local Browser Agent" started debugging this browser` and a button Cancel (a test run of LBA of 2026-11-06 on Chrome 156). It is a sign of Chrome that an extension can read the pages, and LBA never hides it.

### No debugger bar shows

The bar comes when LBA first controls a tab, at a tool call of the agent, and not when Chrome starts. If a call ran in a tab of the agent and no bar shows, another bar of Chrome holds it back: see the next part. While the bar is held back, the tab group of the agent still shows its title "agent · \<client>" (a test run of LBA of 2026-11-07 on Chrome 156), and the badge of the LBA icon is on the toolbar, outside the bars of the page.

### The bar "Continue where you left off" holds the debugger bar back

Chrome shows one such bar at a time in a tab: a bar that came first holds a later bar back until you close it (from the Chromium source). On a new profile, at its first starts, Chrome can show the bar "Continue where you left off". That bar comes first, and the debugger bar and its Cancel wait until you close it (test runs of LBA on Chrome 156 on 2026-11-07 and on Chrome 158 on 2026-11-21). Close that bar with its close button. In those runs, the debugger bar showed less than 2 seconds after the close.

"Stop agent" works at each moment and does not need the debugger bar. The button "Stop agent" of the side panel, the item "Stop agent" of the menu of the LBA toolbar icon, and the shortcut each stopped the agent while the debugger bar was held back (a test run of LBA of 2026-11-25 on Chrome 158).

### You pressed Cancel on the debugger bar

Chrome shows one debugger bar for all the tabs of LBA, and Cancel ends the control of LBA in each of them (from the Chromium source). Cancel does not stop the agent. The first call on such a tab returns `debugger_detached`, with the message `the debugger left this tab` and the fix "Ask the user whether to go on with this tab, then call the tool again." A call that runs at the moment of Cancel returns `debugger_detached` with the fix "Ask the user whether to go on, then call again." Tell the agent whether it may go on with the tab. To stop the agent, use "Stop agent".

## The program does not start

The MCP client shows no LBA tool, or it says that the server `lba` ended or failed. Run this command in Terminal, and do the fix of each fault:

```sh
lba doctor
```

Or, with the full path:

```sh
~/.local/bin/lba doctor
```

When the install command stops, it prints two lines, `install.sh: <reason>` and `The install stopped. Nothing changed.`, and the reason names the fault. LBA needs macOS 26 or later, a Mac with Apple silicon, and Google Chrome in the folder `/Applications`. When the program is in place and its `register` step fails, the install command prints `install.sh: the program is at <path>, but "lba register" failed.` and the command to run when the fault is gone.

### The shell does not find lba

zsh says `command not found: lba`. The folder `~/.local/bin` is not on your PATH. Use the full path `~/.local/bin/lba`, for example `~/.local/bin/lba doctor`. Or put the folder on your PATH: run the line that the install command prints, which step 2 of the [quick start](../../README.md#quick-start) also has, and then open a new Terminal window:

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zprofile
```

The entry of an MCP client has the full path of the program, so the PATH does not change it.

### The path of the home folder is too long

`lba mcp` stops with the line `lba mcp: paths: socket path over limit: <path> is <n> bytes, the limit is 103`, and `lba doctor`, or `~/.local/bin/lba doctor` with the full path, shows the fault `the socket path has <n> bytes, and the limit is 103` in its check `socket path`. A socket path of macOS has at most 103 bytes. LBA puts the socket of each client session at `~/Library/Application Support/lba/sock/<pid>.sock`, and with a process ID of five digits that path is 48 bytes longer than the path of your home folder. So the path of your home folder can have at most 55 bytes. To see its length, run `printf '%s' ~ | wc -c` in Terminal. LBA has no setting for another folder. Use a user account with a shorter home folder path.

### A folder of LBA has a wrong mode

LBA keeps its state in the folder `~/Library/Application Support/lba` and its folder `sock`. Each must be a folder of yours with the mode 0700. LBA never changes a folder that exists. With another mode, `lba mcp` stops with a line that names the folder and ends with `has mode <mode>, want 0700`, for example `lba mcp: paths: bad directory: "<path>" has mode 0755, want 0700`. `lba doctor`, or `~/.local/bin/lba doctor` with the full path, shows the same text in its check `state folder` or `socket folder`. With a wrong mode of the folder `sock`, the program that Chrome starts ends at once too, and the side panel shows "The LBA program stopped."

The step, in Terminal:

```sh
chmod 700 ~/Library/Application\ Support/lba ~/Library/Application\ Support/lba/sock
```

If the folder `sock` does not exist yet, `chmod` says so for it, and the first folder still gets its mode. A folder of another user, or a symbolic link in the place of a folder, gives another text, with `has owner uid` or `is not a real directory`. For it, `lba doctor` gives the fix "Make `<path>` a real folder of this user with mode 0700."

### macOS blocks the program

A copy of the program that a browser downloaded has the quarantine mark of macOS (from general knowledge of macOS). The install command of the README downloads the program with `curl`, which sets no quarantine mark: in a test run of LBA of 2026-12-08 on macOS 26.6.2, the files that `curl` wrote had no quarantine mark, and the program ran. If you got the program in another way, for example with a browser, remove that copy, and use the install command of the [quick start](../../README.md#quick-start):

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/latest/download/install.sh | sh
```

### You moved the program

The native messaging file holds the path of the program at the time of `lba register`. After a move, Chrome cannot find the program: the side panel shows "Chrome cannot find the LBA program." (see that part), and `lba doctor`, or `~/.local/bin/lba doctor` with the full path, shows `the program <path> of the file does not exist` in its check `registration`.

What you do:

1. Run `register` with the program at its new place, for example `~/bin/lba register` for a program in the folder `~/bin`. For a program in `~/.local/bin`, that is `~/.local/bin/lba register`. When the new folder is on your PATH, `lba register` does the same.
2. Change the path in the entry of each MCP client. For Claude Code, run `claude mcp remove --scope user lba`, then add the entry again with the new path, as the quick start says.

## Still not solved

Report the fault at https://github.com/cleotev/browser_agent/issues. The form "Report a fault" there has a field for each of these:

- The output of `lba doctor`, or `~/.local/bin/lba doctor` with the full path.
- The output of `lba version`, or `~/.local/bin/lba version` with the full path.
- The version of Chrome. The line of the check `chrome` of `lba doctor` has it, and so does the page `chrome://version`.
- The text of the error, with the step that gave it: the code, the message, and the fix of a failure, or the text of the side panel with its line "Chrome says: ...".

The report is public. The output of `lba doctor` names your account, in the path of your home folder, and the names of your Chrome profiles: cut them out before you send the report. Do not put a password or a private address in a report.

A security problem does not go to that address. [SECURITY.md](../../SECURITY.md) says where it goes.
