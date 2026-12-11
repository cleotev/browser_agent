# Remove LBA

This guide removes LBA (Local Browser Agent) from your user account: the program `lba`, the LBA extension, and each file of LBA. In the commands, `~` is your home folder.

Do the steps in order. Step 1 comes first: an MCP client entry that stays starts `lba mcp` at the next start of the client, and the program then makes its state folder and its socket folder again.

## 1. Remove the entry in your MCP client

Each MCP client that uses LBA has an entry with the server name `lba`. Remove it:

- Claude Code: run `claude mcp remove --scope user lba`.
- Hermes: run `hermes mcp remove lba` (from the documents of Hermes), or remove the block `lba:` under `mcp_servers:` in the file `~/.hermes/config.yaml`.
- Another client: remove the server `lba` from its config, as the documents of that client say.

Then close each MCP client that uses LBA.

## 2. Run lba uninstall

Run this command in Terminal:

```sh
lba uninstall
```

Or, with the full path:

```sh
~/.local/bin/lba uninstall
```

If an MCP client still uses LBA, the command removes nothing. It prints `lba uninstall: <n> MCP client sessions use LBA now.` and "Close each MCP client that uses LBA, then run `lba uninstall` again.", and it exits with the code 1. Close the client, and run the command again. The flag `--force` makes the command go on: `lba uninstall --force`. Each live client session then gets `no_browser` at its next call.

The command removes, in this order:

1. The native messaging file `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json`, so that Chrome starts the program no more, and each temporary file `lba.host-*.tmp` beside it.
2. The audit log and the recordings, when you say so (see below).
3. The socket folder `~/Library/Application Support/lba/sock`.
4. The files `pairing.json` and `pairing.lock`, and each temporary file `pairing-*.tmp`, in the state folder `~/Library/Application Support/lba`.
5. The state folder, when it is empty.

It prints `removed <path>` for each.

The logs are the audit log `audit.jsonl`, the old audit log `audit.jsonl.1`, and the folder `recordings` with the GIF files of `record_gif`, all in the state folder. On a terminal, the command asks:

```text
Remove the audit log and the recordings? [y/N]
```

Only `y`, `Y`, `yes`, or `Yes` removes them, and each other answer keeps them. The flag `--remove-logs` removes them with no question, and the flag `--keep-logs` keeps them with no question: `lba uninstall --remove-logs` or `lba uninstall --keep-logs`. With no terminal and no flag, the command keeps them. For each log that stays, it prints `kept <path>`, and the state folder then stays too: `kept <state folder>: it is not empty`.

At the end, the command prints the parts that stay. The steps 1 and 3 to 6 of this guide remove them:

```text
These parts stay. The uninstall guide has the step for each (https://github.com/cleotev/browser_agent/blob/main/docs/user/UNINSTALL.md):
  the LBA extension and its stored answers, in each Chrome profile
  the entry of LBA in each MCP client. A client with an entry starts LBA again.
  the program file: <path of this program>
  the config folder: <config folder> (config, policy.md, accounts.md)
  the organization policy file: /Library/Application Support/lba/policy.md
```

After the command, the side panel of LBA, when it is open, shows the block "LBA program" with "Chrome cannot find the LBA program." and the step `lba register`. That is the state after this step, because the command removed the native messaging file. Do not run `lba register`: go on with step 3, which removes the extension and its side panel.

A second run of `lba uninstall` asks no question. It prints `LBA is not installed for this user.`, and when a log is left, one more line: "The audit log and the recordings stay in <state folder>. `lba uninstall --remove-logs` removes them." A second run with the flag, `lba uninstall --remove-logs`, removes the logs, and the state folder when it is empty.

## 3. Remove the extension

In each Chrome profile that has the LBA extension:

1. Open the page `chrome://extensions`.
2. Find Local Browser Agent, click "Remove", and confirm.

Chrome then removes the data that the extension stored in the profile: the sites that you allowed with "Always allow", the categories that you allowed, and the browser ID (from general knowledge of Chrome).

Then remove the folder of the copy from the release zip:

```sh
rm -r ~/lba-extension
```

Also remove the zip file `lba-extension-<version>.zip` from the folder where you ran the download command of the quick start. `<version>` is the version of the release, such as `0.5.0`.

## 4. Remove the program file

```sh
rm ~/.local/bin/lba
```

Do this step after step 2, because step 2 needs the program. If the program is in another place, remove the file that step 2 printed in its line `the program file: <path>`. For example, `go install` puts the program in the folder of `go env GOBIN`, or in the folder `bin` of `go env GOPATH` when `GOBIN` is empty.

If you ran the PATH line that the install command printed, the file `~/.zprofile` has this line, and you can remove the line with a text editor:

```text
export PATH="$HOME/.local/bin:$PATH"
```

## 5. Remove your config folder and your secrets file

The config folder `~/.config/lba` holds the files that you made: the config file `config`, your policy file `policy.md`, and your secrets file `accounts.md`. `lba mcp` makes the folder, with no file in it, when it is missing, so the folder can be there also when you made no file. The files are your data, so `lba uninstall` never removes them or the folder. `accounts.md` holds passwords. If the key `secrets_file` of your config names another file, that file is your secrets file: remove it too. If an MCP client entry set `LBA_HOME`, the config folder is the folder of `LBA_HOME`: remove the files `config`, `policy.md`, and `accounts.md` in it, and remove that folder only when LBA made it and it holds nothing else.

```sh
rm -r ~/.config/lba
```

## 6. Remove the organization policy file

The file `/Library/Application Support/lba/policy.md` exists only when an administrator of this Mac made it. The user root owns it, so an administrator removes it, and then its folder when the folder is empty:

```sh
sudo rm '/Library/Application Support/lba/policy.md'
sudo rmdir '/Library/Application Support/lba'
```

## 7. The logs, if you kept them

If step 2 kept the logs, they are in the state folder: the files `~/Library/Application Support/lba/audit.jsonl` and `~/Library/Application Support/lba/audit.jsonl.1`, and the folder `~/Library/Application Support/lba/recordings`. This command removes the state folder with them:

```sh
rm -r ~/Library/Application\ Support/lba
```

## The Full Disk Access grant

If you gave Full Disk Access to an app for LBA (the part "macOS does not let LBA read the profile list" of [FAULTS.md](FAULTS.md#macos-does-not-let-lba-read-the-profile-list)), you can turn it off: System Settings > Privacy & Security > Full Disk Access. LBA cannot change a grant of macOS.

## What stays in Chrome

LBA worked in your real Chrome profile. So Chrome keeps the history of the pages that the agent opened, the files that the agent downloaded with your allow, and each sign-in. These are data of Chrome, and you remove them with the tools of Chrome.

Chrome also saved each tab group of the agent as a saved tab group, with a button on the bookmarks bar and a title that starts with `agent ·` or `disconnected ·`. LBA cannot remove a saved group. To delete one, open the menu of its button, choose "Delete group", and confirm with "Delete Group" (a test run of LBA of 2026-12-03 on Chrome 158, which deleted 15 such groups). The part "The tab groups that Chrome saves" of [LIMITS.md](LIMITS.md#the-tab-groups-that-chrome-saves) has more.

## Check

Run this command in Terminal. For each path, it must print "No such file or directory":

```sh
ls -d ~/.local/bin/lba ~/.config/lba ~/Library/Application\ Support/lba ~/Library/Application\ Support/Google/Chrome/NativeMessagingHosts/lba.host.json ~/lba-extension
```

The last path is the folder of the copy from the release zip. Also check that the zip `lba-extension-<version>.zip` is gone from the folder of the download, and that the list of each MCP client has no `lba`: for example `claude mcp list` for Claude Code, or `hermes mcp list` for Hermes.
