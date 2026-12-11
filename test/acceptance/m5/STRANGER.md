# The stranger test: the recipe of gate step S1

This file is the recipe of chain claim CC8 (#511; plan 7.3, AM26, AM73). Claim: a person with only the public documents installs LBA and completes T8. Entry: a new tart guest with Google Chrome, no repository, and the public quick start; a subagent types each command and makes each click through `uidrive`. Exit: at least 9 of the 10 T8 runs pass their check on the report of the page server, through Claude Code, and each task passes one time or more (AM26); a second subagent finds no step in the record that the documents do not give; and each read after the uninstall guide finds nothing (AM73). Broken looks like: T8 passes, and the record has a step from outside the documents.

The real run is gate step S1 (plan 14.4, AM48, AM73; `test/acceptance/M5.md`, S1). It runs after gate step PUB, on the remote Mac, with a gate subagent, a second subagent as the judge, and a model credential that the person puts into the guest (plan 10.3). The issue #511 wrote this file and ran only what runs on the host with no guest, no Chrome, and no model: the dry run of the check rows and the self-check of part 8.

The files:

- `test/acceptance/m5/STRANGER.md`: this recipe, parts 0 to 9.
- `test/acceptance/m5/stranger/t8_run.sh`: the guest helper. One T8 run of one task through `claude -p`, with the log lines of that run in a file of their own.
- `test/acceptance/m5/stranger/t8.json`: the check rows. Ten rows with no Chrome, one for each run, with the `report` checks of the task. The folder is not `test/acceptance/m5/rows/`, so `make acceptance-m5` and `make acceptance-m5-lifecycle` (gate steps G1 and G2) do not run them.

## Part 0. Rules

- One live run at a time on the computer, with the screen unlocked (plan 10.3). In this file, the host is the Mac that runs tart, and the guest is the macOS guest of part 2.
- The parts of the gate step (plan 14.4, AM73). Gate step S1 is the parts 1 to 4, then part 5 (the uninstall guide, in the same guest), then the check command of part 4 and the judge of part 7. The subagent writes the record of part 6 from part 2 on. Part 8 is a self-check on the host that needs no guest, and part 9 has the limits.
- The stranger subagent gets this file and the public documents of the public repository `cleotev/browser_agent` (plan AM37): `README.md` and each file of `docs/user/` that `README.md` links, at the commit of part 3. It reads no other file of that repository and no file of the private repository `cleotev/browser_agent-dev`: not `docs/DEV_SETUP.md`, not the spec, not a plan, and not the source.
- Each command that it types in the guest and each click is one line of the record, with its kind. `doc`: a public document gives the step, and the line names the document and the heading. `instrument`: this recipe gives the step (the guest, the page server, a T8 prompt, a read for a check). `none`: no document and no part of this recipe gives the step.
- When the subagent cannot go on with the documents, it does what is necessary and writes a `none` line. It does not hide the step, because the judge needs it.
- No key and no token goes into a record, a log, an image, or a command line.
- The host commands are for zsh and for bash, and they run from the root of the repository. The guest commands go through the function `G` of part 1, which runs one command in the guest with `tart exec`. A function, and not a variable, because zsh does not split an unquoted variable into words.

## Part 1. The stage (on the host)

The stage is the only folder of the author that the guest sees, and the guest sees it read-only. It holds the instruments of the test and no part of the install. Run these commands from the root of the repository:

```sh
make gate-run-tools            # builds uidrive, server, and probe in test/gate/bin
STEP=s1
STAGE=$HOME/lba-stranger/stage
OUT=$HOME/lba-gate-evidence/m5/$STEP-$(date -u +%Y%m%dT%H%M%SZ)
rm -rf "$STAGE"; mkdir -p "$STAGE" "$OUT/runs" "$OUT/img" "$OUT/docs"
cp test/gate/bin/uidrive test/gate/bin/server test/gate/bin/probe "$STAGE/"
cp -R test/pages "$STAGE/pages"
cp test/acceptance/m3/tasks/t8.json test/acceptance/m5/stranger/t8_run.sh "$STAGE/"
(cd "$STAGE" && ls -A)         # pages, probe, server, t8.json, t8_run.sh, uidrive
cat > "$HOME/lba-stranger/env.sh" <<EOF
STEP='$STEP'
STAGE='$STAGE'
OUT='$OUT'
VM='lba-$STEP'
S='/Volumes/My Shared Files/stage'
O='/Volumes/My Shared Files/out'
G() { tart exec "\$VM" "\$@"; }
EOF
. "$HOME/lba-stranger/env.sh"
```

The stage has `uidrive`, `server`, `probe`, `pages/`, `t8.json`, and `t8_run.sh`, and no other file. It has no `lba`, no extension, and no document. `t8.json` of the stage is the task file of M3, and `t8_run.sh` reads its prompts. No step of this recipe runs `probe`: the guest kit of #512 (gate step INV-G) uses the same layout of the stage. `$OUT` is a new, empty folder for the run, outside the repository (spec 17.6, item 30). For a trial run, `STEP` is `trial-<issue>`.

Each tool call of a subagent can be a new shell, with no variable and no function of an earlier call. So part 1 writes the names of the run into the file `~/lba-stranger/env.sh`, and each block of the parts 2 to 5 that runs on the host starts with `. ~/lba-stranger/env.sh`. `$S` and `$O` are the paths of the stage and of `$OUT` in the guest.

## Part 2. The guest

A new clone of the cached image, with the two shares and the default network:

```sh
. ~/lba-stranger/env.sh
tart clone ghcr.io/cirruslabs/macos-tahoe-base:latest "$VM"    # the cached image; if tart starts a download, stop
nohup tart run --dir=stage:"$STAGE":ro --dir=out:"$OUT" "$VM" > "$OUT/tart-run.log" 2>&1 &   # a window; the default network
test/gate/awake.sh $!                           # holds the display of the host awake while the guest runs (issue 91)
for i in $(seq 60); do G /usr/bin/true 2> /dev/null && break; sleep 5; done   # at most 5 minutes for the agent of the guest
G /usr/sbin/sysctl -n hw.model                  # VirtualMac...: the record has it
G /usr/bin/sw_vers
G /usr/bin/csrutil status                       # "disabled": the image has SIP off (plan D26)
G /bin/ls "/Volumes/My Shared Files"            # only: out, stage
G /bin/sh -c 'id -un; echo "$HOME"; pwd'        # the account of the guest and its home folder; pwd is the folder of tart exec
G /bin/zsh -lc 'brew install cliclick'          # uidrive clicks through cliclick
G "$S/uidrive" check                            # accessibility=true screen_recording=true screen_locked=false cliclick=true
```

`tart run` must outlive the command that starts it: in Claude Code, a call with `run_in_background`, or the `nohup` line above. If the guest does not answer in 5 minutes, or `echo "$HOME"` prints nothing, stop: each guest form of this recipe needs the agent of the guest and `HOME`.

The Full Disk Access rows of the guest (plan AM63), with the read-only query of row K14 of #482 (`tcc_rows` in `test/investigate/m5/k14_guest.sh`), on the database of the user and on the database of the system:

```sh
. ~/lba-stranger/env.sh
G /bin/sh -c "for db in \"\$HOME/Library/Application Support/com.apple.TCC/TCC.db\" '/Library/Application Support/com.apple.TCC/TCC.db'; do echo \"== \$db\"; /usr/bin/sqlite3 -readonly \"\$db\" \"select client, client_type, auth_value, auth_reason from access where service = 'kTCCServiceSystemPolicyAllFiles'\" 2>&1; done" | tee "$OUT/fda-rows.txt"
```

If a step of the documents meets state B9 of the pick ("macOS does not let LBA read the profile list of Chrome."), the subagent gives the grant by real clicks in System Settings, as the quick start says, with the password of the guest account, and the judge counts that as a step of the documents. The subagent then reads the rows again with the same command.

Then the three things that a stranger has before the quick start:

- **Google Chrome**, installed new from the download of Google: the disk image of the stable channel, copied to `/Applications`. For example (the address of the disk image is from general knowledge, and no run of this recipe used it yet): `G /bin/zsh -lc 'cd ~ && curl -fsSLO https://dl.google.com/chrome/mac/universal/stable/GGRO/googlechrome.dmg && hdiutil attach -nobrowse googlechrome.dmg && cp -R "/Volumes/Google Chrome/Google Chrome.app" /Applications/ && hdiutil detach "/Volumes/Google Chrome" && rm googlechrome.dmg'`. The subagent starts Chrome one time, closes the pages of the first run, and ends it with Command+Q. The record has the Chrome version: `G "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --version`.
- **Claude Code**, installed with the install command of its public documents. The record has `claude --version`. This part changes no shell file. If the installer says that its folder is not on the PATH, part 2 calls the client by the path that the installer printed (for the native installer `~/.local/bin/claude`), and the PATH step of the quick start in part 3 then meets the guest as it meets a stranger.
- **The model credential.** This is the one step of the person. The person writes the file `~/.lba-stranger-env` in the guest, with mode 0600 and one line `export ANTHROPIC_API_KEY=...` or `export CLAUDE_CODE_OAUTH_TOKEN=...`. The subagent tests only that the file is not empty: `G /bin/sh -c 'test -s ~/.lba-stranger-env'`. No command prints the value. The file ends with the guest (`tart delete`, part 5).

The first start of Claude Code. A stranger who uses Claude Code has passed its first-start screens before the quick start, as with Chrome. So part 2 starts it one time in the Terminal app of the guest, with the forms of part 3 ("A session in Terminal"): `G /usr/bin/open -a Terminal`, then the line `. ~/.lba-stranger-env` (the credential of the file, for this Terminal session; it prints nothing), then `claude` (or the full path of the installer). The subagent passes the screens: the theme, the use of the credential of the file, and the trust of the home folder, with an image of each. Then it types `/exit` and quits Terminal. Each later session of the client in Terminal starts with the same line `. ~/.lba-stranger-env`, and the record has that line as an `instrument` line of this part.

Before the first step of a document, the guest has these added things and no other: Google Chrome, Claude Code, the credential file of the person, `cliclick`, and the two shares `stage` (read-only) and `out`. It must not have: a mount of the repository, a file of the checkout, the `lbatest` build, the gate copy of the extension, Go for a build of LBA, or a credential of the author for GitHub. The record keeps the output of these checks, each of which must find nothing:

```sh
. ~/lba-stranger/env.sh
G /bin/sh -c 'ls -d ~/.local/bin/lba ~/.config/lba "$HOME/Library/Application Support/lba" "$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json" 2>&1'
G /bin/zsh -lc 'claude mcp list'                # no server lba (with the full path of the client, when it is not on the PATH)
G /bin/zsh -lc 'command -v go'                  # nothing, and the exit code 1
```

## Part 3. The stranger steps

The documents. The subagent gets the documents from the public `main` of `cleotev/browser_agent`, at the commit that it records at the start of the run (plan AM48). It gets them on the host, and not from the checkout:

```sh
. ~/lba-stranger/env.sh
V=<the version of the release, from the page of the release>   # https://github.com/cleotev/browser_agent/releases/latest
C=$(git ls-remote https://github.com/cleotev/browser_agent.git refs/heads/main | cut -f1)   # the commit of the public main at the start
echo "$C" > "$OUT/commit.txt"
printf "V='%s'\nC='%s'\n" "$V" "$C" >> ~/lba-stranger/env.sh
curl -fsSL "https://raw.githubusercontent.com/cleotev/browser_agent/$C/README.md" -o "$OUT/docs/README.md"
mkdir -p "$OUT/docs/docs/user"
for f in $(grep -o 'docs/user/[A-Za-z0-9_-]*\.md' "$OUT/docs/README.md" | sort -u); do
  curl -fsSL "https://raw.githubusercontent.com/cleotev/browser_agent/$C/$f" -o "$OUT/docs/$f"
done
(cd "$OUT/docs" && shasum -a 256 README.md docs/user/*.md) > "$OUT/docs.sha256"
```

So it gets each file of `docs/user/` that `README.md` links in the same way, from the same commit `$C`, below `$OUT/docs/`. The assets (`install.sh`, the archive, its checksum, and the zip) come from the tag `v$V` of the release, through the addresses that the documents give. The subagent gets no asset from `main`. A pushed tag never moves, and the public `main` never names a version with no release (plan AM48). A document repair after a failed S1 goes to the public `main` by a document commit. The one rerun then starts at part 1 again, with a new `$OUT` and a new guest, because part 5 deleted the guest of the first run and a used guest has the install. At this part it records the new commit and reads the documents of that commit, with the assets of the same tag.

The fixed addresses (plan AM38). The file `release/addresses.txt` of #515 has one address in each line: each address that a shipped file holds (the quick start address, the fault guide address of the panel link, the uninstall guide address that `lba uninstall` prints, and the report address). The subagent gets the file from the same commit and requests each line from the guest. Both commands are `instrument` lines:

```sh
. ~/lba-stranger/env.sh
curl -fsSL "https://raw.githubusercontent.com/cleotev/browser_agent/$C/release/addresses.txt" -o "$OUT/addresses.txt"
G /bin/sh -c 'while read -r a || [ -n "$a" ]; do case $a in "" | "#"*) continue ;; esac; printf "%s %s\n" "$(/usr/bin/curl -sI -o /dev/null -w "%{http_code}" "$a")" "$a"; done < "/Volumes/My Shared Files/out/addresses.txt"' | tee "$OUT/addresses-read.txt"
```

Expected: `addresses-read.txt` has one line for each address of the file, and each line starts with `200`. A line with another code is a finding of the run, and question 7 of the judge form reads it. If the file is not at the commit, stop: gate step PUB comes after #515.

The steps of the quick start. The subagent then does the steps of the quick start in the order of the document. Where a step gives a choice, it takes the form of the hop of the chain: the install command (not the form that reads the script first, and not the build with Go), the zip of the release, and the entry of Claude Code. This recipe gives no command of the quick start. It gives only the hops in their order and the read after each hop, which is an `instrument` line:

| Hop (plan 7.3) | The read after it | Expected |
|---|---|---|
| The install command | `G /bin/zsh -lc '~/.local/bin/lba version'` and `G /bin/sh -c 'ls "$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts"'` | `lba <V>`, and `lba.host.json` |
| The extension ("load unpacked" from `lba-extension-<V>.zip` of the release) | `G "$S/uidrive" list <pid> --contains "LBA program"` with the side panel open, and `G /bin/zsh -lc '~/.local/bin/lba doctor'` | no match (exit 4 with more than 2 nodes), and no line that starts with `fault` |
| The client entry | `G /bin/zsh -lc 'claude mcp list'` | a line for the server of LBA |
| The first use, with the first prompts | the image of each prompt before its click | each prompt and each button is one that a document names |

After the install command, the read of the registration file also checks its content, as row `CC1-install` of `test/acceptance/m5/rows/cc1.json` does on the host. It prints `true` and exits 0:

```sh
. ~/lba-stranger/env.sh
G /bin/sh -c '/usr/bin/jq -e --arg p "$HOME/.local/bin/lba" ".path == \$p and .allowed_origins == [\"chrome-extension://agmbedgicndepfbaimjnlidgbflgijio/\"]" "$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json"'
```

The read of `lba doctor` after the extension also wants no line `fix:` and the line `ok program: lba <V>, protocol `, as in the same row.

A check that a document asks for, such as the compare of the extension ID on the card or a run of `lba doctor`, is a `doc` line. The reads of the table are `instrument` lines, also when they run the same command.

How the subagent types and clicks:

- **A command of a document**: `G /bin/zsh -lc 'cd ~ && <the command, word for word>'`. The record has the command and the first 20 lines of its output. A new Terminal window opens in the home folder, and `tart exec` gives no promise of its working folder, so the form starts with `cd ~` (the download of the zip and its `unzip` write into the working folder, and the uninstall guide removes the zip from it). A command with a single quote goes to the guest in double quotes, with each `$` and `"` of the command escaped: for example the PATH line below is `G /bin/zsh -lc "cd ~ && echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.zprofile"`, and the record has the command of the document as it is.
- **The PATH.** `install.sh` changes no shell file. When `~/.local/bin` is not on the PATH, it prints the one line that adds it, and the quick start has that line as a step (plan AM8). The line is `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zprofile` (plan AM49). So the subagent runs it as a `doc` line. The command form of this recipe, `/bin/zsh -lc`, is a login shell with no terminal, and a login shell reads `~/.zprofile`. So after that step, the form finds a bare `lba` command of a document (`lba version`, `lba doctor`, `lba uninstall`). Each command is a new login shell, as a new Terminal window is. Each read of this recipe names the full path `~/.local/bin/lba`, so no read needs the PATH.
- **The zip of gate step S1.** "Load unpacked" uses `lba-extension-<V>.zip` of the release. Its manifest keeps `key`, so the unpacked copy has the extension ID `agmbedgicndepfbaimjnlidgbflgijio` and the registration file of the install command accepts it (plan AM7, AM66).
- **The pid of Chrome**: `G /usr/bin/pgrep -x "Google Chrome"`. Each `uidrive` call on Chrome names that pid. After part 2, Chrome does not run (Command+Q), and a Chrome can also run with no window, so that `activate <pid>` exits 3 (the S1 run on the VM of the agents, 2026-12-10). So before the first act in Chrome, `G /usr/bin/open -a "Google Chrome"` starts Chrome or opens a window of it, and then `pgrep` gives the pid. That is the act "Open `chrome://extensions` in Chrome." of the quick start, so its line is a `doc` line with the source of that item.
- **An address**: `G "$S/uidrive" activate <pid>`, `key <pid> cmd+l`, `type <pid> <address>`, `key <pid> return`.
- **A button of a web page** (for example a button of an LBA prompt, or "Load unpacked" on `chrome://extensions`): `G "$S/uidrive" list <pid> --role AXButton --name "<text>"`, and then `click-on` with the same select (`test/gate/README.md`, `click-on`). `--name` takes a prefix, so `Allow` also selects `Allow once`: with more than one match, `--index <n>` takes the button whose full text is the answer. A prompt takes no click in its first 500 ms, so the subagent clicks one second or more after it first sees the prompt. When `click-on` exits 3 (the focus guard), it runs `activate <pid>` one time and clicks again. When the same prompt still shows 5 seconds after a click, that click did not take, and the subagent clicks the same answer again (`test/README.md`, "The answers of a person": the rules that `clientrun` measured). The point of a `click-on` must be on the screen and above the Dock, and `click-on` does not check that. In the rerun on the VM of the agents (2026-12-11), the Chrome window reached below the screen, and a `click-on` of "Remove" in the uninstall landed on the Dock and opened Mail. So the subagent compares the frame that `list` prints for the button with the screen. When the button lies under the Dock or below the screen, `press <pid> --role AXButton --name "<text>" --index <n> --action AXScrollToVisible` on a control below it scrolls the page, and then `click-on` runs as usual. The scroll is the form of the act, as the judge of that run found.
- **A control of the own window of Chrome** (for example a toolbar button): `G "$S/uidrive" press <pid> --role AXButton --name "<text>"`.
- **A file panel** (S1, "load unpacked"): clicks only, the form that ran in the S1 run on the VM of the agents (2026-12-10, Chrome 159, macOS 26.6.2). `click-on <pid> --role AXStaticText --name <the account name>` (the home folder in the sidebar of the panel), then `click-on <pid> --role AXTextField --name lba-extension --index 0` (the row of the folder), then `click-on <pid> --role AXButton --name Select`. This is the form of the act "choose the folder" of the quick start. Send no key while the panel shows: the keys of `key <pid>` reach the browser window behind the panel and not the panel. In that run, `cmd+shift+g` opened the find bar of Chrome, and its close was a step from outside the documents (a `none` line). When the sidebar has no home folder, the subagent takes an image, does not use keys, and writes what it did.
- **An image** before and after each click: `G "$S/uidrive" shot <pid> "$O/img/<nn>-<name>.png"`. A prompt in a window of its own: `windows <pid>` gives the id of the window, and `shot <pid> <png> <id>` takes it.
- **A session in Terminal.** Step 5 of the quick start runs the client in Terminal (`claude`) and talks to it, and the command form above has no terminal. So the subagent uses the Terminal app of the guest: `G /usr/bin/open -a Terminal`, the pid from `G /usr/bin/pgrep -x Terminal`, a wait until `windows <tpid>` lists a window (as `open_terminal` of `test/investigate/m5/k14_guest.sh`), then for each line `activate <tpid>`, `type <tpid> '<the line>'`, `key <tpid> return`, and an image of the window after each answer of the client. The session starts with the line `. ~/.lba-stranger-env` of part 2. In the home folder, Claude Code asks for the trust of the folder at the start of each session, and not only at the first start ("This is your home folder, so Yes lasts for this session only", Claude Code 2.1.341). The subagent answers "Yes, I trust this folder" each time, and the line is an `instrument` line of part 2 (the first-start screens of the client). When `pgrep -x Terminal` prints nothing, the pid comes from `G /bin/ps -axo pid,comm` (the line that ends in `Terminal.app/Contents/MacOS/Terminal`). When a Terminal runs already with a window that is not of this test (the VM of the agents), the form is `G /usr/bin/open -n -a Terminal`, a second Terminal process, and the subagent types into and quits only that pid. A question of the client in the session (for example "may it use this tool") gets the answer that the document gives, with `key <tpid> return` or the number of that answer.
- No step uses a Chrome flag, a policy, the CDP command `Extensions.loadUnpacked`, or `scratch`. Those are tools of the gate, and a stranger does not have them (research, STE-12).

## Part 4. T8

The page server and the pages are instruments. First, if the session of step 5 of the quick start still runs, the subagent ends it (`/exit` in the session, then it quits Terminal), so that each T8 run is the one client of LBA. That is an `instrument` line of this part. Then the server runs in the guest, on the address that the tasks name:

```sh
. ~/lba-stranger/env.sh
G /bin/sh -c "nohup '$S/server' --addr 127.0.0.1:8765 --pages '$S/pages' --log '$O/server.log' > /dev/null 2>&1 &"
G /usr/bin/curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8765/m3/t8/list.html     # 200
```

The server needs a moment to start: if the read does not print `200`, the subagent runs it again after a second.

The five tasks are `t8-list`, `t8-table`, `t8-form`, `t8-search`, and `t8-links`, with two runs each (spec section 10, T8). The subagent runs the five tasks in this order with the run number 1, then the five again with the run number 2, one run at a time. For each task and each run number:

```sh
. ~/lba-stranger/env.sh
G /usr/bin/env LBA_STRANGER_OUT="$O" /bin/zsh -lc "'$S/t8_run.sh' t8-list 1"
```

The run must outlive the call that starts it, so that the subagent can answer the prompts while it goes on: in Claude Code, a call with `run_in_background`, and with no `&` at the end of the line, so that the notice of the end of the call comes when the run ends. It ends with the line `t8_run.sh: <task> run <n>: client exit <code>, <count> log lines`, at the latest at the limit of 300 seconds. The next run starts only after that line, so that each run is the one client of LBA and its log holds only its own lines. The helper runs Claude Code with the user entry that the quick start made: its `claude` line is the line of the M3 template (`test/acceptance/m3/clients/claude/client.json`) without `--mcp-config`, `--strict-mcp-config`, `--setting-sources ""`, `--disable-slash-commands`, the `--tools ""` of the mode `eager`, and the `env` block, so it is the form that a stranger runs. Each T8 record of M3 through Claude Code has `--tools ""`, so gate step S1 is the first T8 record of this form (plan 4.5; plan 4.6, Q8 (a)). The helper refuses to run on a computer that is not this guest, with one line and the exit code 1.

While a run goes on, the subagent reads the window of Chrome every 2 seconds for a button of an LBA prompt (`G "$S/uidrive" list <pid> --role AXButton`). It answers a prompt only as a document says, and each answer is a `doc` line with its image. A prompt that no document names gets a `none` line. The first run asks for the site of the page server, and the answer comes from the quick start.

After the ten runs, the check runs on the host. `$OUT/runs/` has one file `<task>-<n>.log` for each run, with the lines that the page server wrote in that run.

```sh
. ~/lba-stranger/env.sh
LBA_GATE_OUT="$OUT/t8" LBA_STRANGER_RUNS="$OUT/runs" test/gate/bin/gaterun run \
  --table test/acceptance/m5/stranger --step g1 --bin test/gate/bin --record "$STEP-t8.md" --evidence "$STEP-t8"
cp "$OUT/t8/$STEP-t8.md" "$OUT/$STEP-t8.md"   # the record of the ten rows, for parts 6 and 7
```

The runner prints `PASS` or `FAIL` for each of the ten rows, and it exits 1 when a row fails. The bar of T8 is the bar of the spec, 90 percent (plan AM26): T8 passes when at least 9 of the ten rows have `PASS` and each of the five tasks has `PASS` for one run or more. So one failed run still passes T8, and a task with two failed runs does not. The subagent reads the ten lines of the record for this, and not the exit code. The flags `--record` and `--evidence` are those of the M3 runner (`test/gate/gaterun/main.go`, `runOptions`). Each row first adds the log lines of its run to the server log of the check run, so its `report` checks see only that run (`test/README.md`, "The checks").

## Part 5. The uninstall guide

This part is the end of gate step S1, in the guest of the parts 2 to 4 (plan AM73). After T8, the subagent does each step of the uninstall guide (`docs/user/UNINSTALL.md` of `$OUT/docs/`, UC10) in the order of the document, with the forms of part 3. Then these reads must find nothing:

```sh
. ~/lba-stranger/env.sh
G /bin/sh -c 'ls -d ~/.local/bin/lba ~/.config/lba "$HOME/Library/Application Support/lba" "$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json" "$HOME/lba-extension" "$HOME"/lba-extension-*.zip 2>&1'
G /bin/zsh -lc 'claude mcp list'
```

The last path of the first read is the zip of part 3, which the download put in the home folder (the form `cd ~`). A thing that the guide says the person can keep (the audit log after the answer "n") is no finding. The subagent answers "y" to the question about the logs, so that the read can find nothing.

A terminal for `lba uninstall` (plan AM58). The command asks its question only with a terminal on stdin (rule E3), and the command form of part 3 gives none. So this one command of the guide runs through `/usr/bin/expect`, which gives it a terminal and types the answer. The form is the form of the row `CC4-uninstall` of #501, with the answer "y". First the check that the guest has the program, then the script, then the run:

```sh
. ~/lba-stranger/env.sh
G /bin/test -x /usr/bin/expect                        # exit 0: the guest has expect
cat > "$OUT/uninstall.exp" <<'EOF'
set timeout 30
spawn lba uninstall
expect {
  -ex {Remove the audit log and the recordings? [y/N]} { send "y\r" }
  timeout { exit 98 }
  eof { exit 99 }
}
expect eof
catch wait r
exit [lindex $r 3]
EOF
G /bin/zsh -lc "cd ~ && /usr/bin/expect '$O/uninstall.exp'"   # the login shell reads ~/.zprofile, so expect finds lba
```

The `spawn` line has the command of the guide, word for word. The braced argument of `expect` starts with a line end, so `expect` reads it as a list of patterns and not as one pattern (`test/README.md`, the note on `CC4-uninstall`). The script exits with the exit code of the command. It exits 98 when the question does not come in 30 seconds, and 99 when the command ends with no question. The record has the run as one `doc` line with the command `lba uninstall` and the answer "y", and a note that `expect` gave the terminal. The check and the write of the script are `instrument` lines. On the host of #511, the script with `/usr/bin/true` in the place of `lba uninstall` exits 99 (part 8).

The fallback (plan AM58). If the check finds no `/usr/bin/expect`, or the script exits 98 or 99, the guest gives no terminal. The subagent then follows the branch of the guide with no terminal: `lba uninstall` keeps the logs and prints their paths, and step 7 of the guide removes them. The record says so, and the judge accepts that as the path of the documents.

After the reads, the subagent stops and deletes the guest: `tart stop "$VM"`, then `tart delete "$VM"`. The credential file of the person ends with it. The check command of part 4 and the judge of part 7 need only `$OUT`.

## Part 6. The record

The file `$OUT/<step>-steps.md`, which the subagent writes as it goes:

```
Step: S1      Date (UTC):      Release:      Guest: macOS <version>, Chrome <version>, Claude Code <version>
Documents: the public main at commit <the line of $OUT/commit.txt>; <each file of $OUT/docs with its SHA-256>

| # | Time (UTC) | Kind | Source (document, heading) | Command or click, word for word | What the subagent saw | Image |
|---|---|---|---|---|---|---|
```

`Kind` is `doc`, `instrument`, or `none`. A `doc` line with no source is a fault of the record. The SHA-256 of each document comes from `$OUT/docs.sha256`. The lines of part 2 come first: the output of each read that must find nothing, the versions, and the file `fda-rows.txt`. The end of the file has the ten lines of `<step>-t8.md`, the lines of `addresses-read.txt`, and the output of the reads of part 5.

## Part 7. The judge

The second subagent gets `$OUT/docs/`, `$OUT/<step>-steps.md`, `$OUT/img/`, `$OUT/<step>-t8.md`, and `$OUT/addresses-read.txt`, and this file for question 2. The table of part 3 is not a source of steps for it: only a file of `$OUT/docs/` is a document. It answers in `$OUT/<step>-judge.md`:

```
1. For each doc line: does the document, at that heading, give this command or this click? yes | no | unclear, with the sentence of the document.
2. For each instrument line: is the step one of part 1, 2, 3 (a read), 4, or 5 of the recipe, and does it change no state of the install? yes | no | unclear.
3. Has the record a line of kind none? yes | no, with each line number.
4. For each image: does it show what its line says? yes | no | unclear.
5. Have at least 9 of the ten rows of <step>-t8.md the result PASS, and has each of the five tasks PASS for one run or more? yes | no.
6. Did each read of part 5 find nothing? yes | no.
7. Has addresses-read.txt one line for each address, and does each line start with 200? yes | no, with each line that does not.
Verdict: pass | fail | unclear.
```

The verdict is `pass` only when answer 3 is `no`, answer 5 is `yes`, answer 6 is `yes`, answer 7 is `yes`, and each answer of 1, 2, and 4 is `yes`. One `no` in 1, 2, 4, 5, 6, or 7, or one `none` line, gives `fail`, also when T8 passed. So one line of kind `none`, or one `doc` line that the document does not give, makes the verdict `fail`, also when T8 passed its bar. A record in which `lba uninstall` ran with no terminal and step 7 of the guide then removed the logs is the path of the documents (plan AM58): the judge gives no `no` for it. An `unclear` with no `no` gives `unclear`, and that goes to the person (as gate step IMG).

The form of an act is no step of its own. For a `doc` line, the judge asks whether the document gives the act or the command that the line names. The `uidrive` forms of part 3 (the keys of an address, of a file panel, and of a session in Terminal), the command form `G /bin/zsh -lc 'cd ~ && ...'`, and the quoting of a command are only the way that the subagent makes that act in the guest.

A sample. The record has four lines, and its third line is `none`:

| # | Time (UTC) | Kind | Source (document, heading) | Command or click, word for word | What the subagent saw | Image |
|---|---|---|---|---|---|---|
| 1 | 10:02:05 | instrument | STRANGER.md, part 3 (a read) | `G /bin/zsh -lc '~/.local/bin/lba version'` | `lba 0.5.0` | - |
| 2 | 10:04:30 | doc | README.md, "3. Install the extension", item 3 | `G "$S/uidrive" click-on <pid> --role AXButton --name "Load unpacked"` | the file panel opened | 012-load-unpacked.png |
| 3 | 10:06:12 | none | - | the mode register of the program, typed by hand | the subagent ran `lba register` by hand, and no document says so | - |
| 4 | 10:07:40 | instrument | STRANGER.md, part 3 (a read) | `G /bin/zsh -lc '~/.local/bin/lba doctor'` | no line starts with `fault` | - |

Its `<step>-t8.md` has ten `PASS` rows:

```
| Date | Chrome | ID | Result | Evidence |
|---|---|---|---|---|
| 2026-12-08 | - | S-t8-list-1 | PASS | s1-t8/S-t8-list-1/ |
| 2026-12-08 | - | S-t8-list-2 | PASS | s1-t8/S-t8-list-2/ |
| 2026-12-08 | - | S-t8-table-1 | PASS | s1-t8/S-t8-table-1/ |
| 2026-12-08 | - | S-t8-table-2 | PASS | s1-t8/S-t8-table-2/ |
| 2026-12-08 | - | S-t8-form-1 | PASS | s1-t8/S-t8-form-1/ |
| 2026-12-08 | - | S-t8-form-2 | PASS | s1-t8/S-t8-form-2/ |
| 2026-12-08 | - | S-t8-search-1 | PASS | s1-t8/S-t8-search-1/ |
| 2026-12-08 | - | S-t8-search-2 | PASS | s1-t8/S-t8-search-2/ |
| 2026-12-08 | - | S-t8-links-1 | PASS | s1-t8/S-t8-links-1/ |
| 2026-12-08 | - | S-t8-links-2 | PASS | s1-t8/S-t8-links-2/ |
```

The judge answers: 1 yes (line 2: README.md, "3. Install the extension", item 3, "Click "Load unpacked"."); 2 yes (lines 1 and 4 are reads of part 3); 3 yes, line 3; 4 yes; 5 yes; 6 yes; 7 yes. Verdict: `fail`, because line 3 is a step from outside the documents, although T8 passed its bar.

## Part 8. The self-check (on the host; no Chrome, no guest, no model)

It shows that the check rows can pass and can fail. It starts `test/gate/bin/server` on a free port with a log file. For each task it sends one request for each `match` of the task with `curl`, and it copies the new log lines to `runs/<task>-1.log` and `runs/<task>-2.log` of a temporary folder. The two answer tasks and the form task use a form post. The other matches are `GET` requests with the keys of the match as the query. Then it runs the check command of part 4 with `LBA_STRANGER_RUNS` on that folder, three times. Run it from the root of the repository, after `make gate-run-tools`:

```sh
SC=$(mktemp -d "${TMPDIR:-/tmp}/lba-stranger-self.XXXXXX")
mkdir "$SC/runs"
test/gate/bin/server --addr 127.0.0.1:0 --pages test/pages --log "$SC/server.log" 2> "$SC/server.err" &
SERVER=$!
for i in 1 2 3 4 5 6 7 8 9 10; do grep -q '^listening on http://127' "$SC/server.err" && break; sleep 0.5; done
PORT=$(sed -n 's|^listening on http://127\.0\.0\.1:\([0-9]*\)$|\1|p' "$SC/server.err")
B=http://127.0.0.1:$PORT
mark=0
take() { tail -c +$((mark + 1)) "$SC/server.log" > "$SC/runs/$1.log"; mark=$(($(wc -c < "$SC/server.log"))); }
for n in 1 2; do
  curl -s --data-urlencode 'answer=reef 294' "$B/204?page=t8-list&ev=answer"; take "t8-list-$n"
  curl -s --data-urlencode 'answer=208.00' "$B/204?page=t8-table&ev=answer"; take "t8-table-$n"
  curl -s --data-urlencode 'name=Test User' --data-urlencode 'email=test@example.com' --data-urlencode 'city=Berlin' \
    --data-urlencode 'postcode=10115' "$B/204?page=t8-form2&ev=submit&trusted=true"; take "t8-form-$n"
  curl -s "$B/204?page=t8-search&ev=search&v=lantern&trusted=true"
  curl -s "$B/204?page=t8-search&ev=click&id=r1&trusted=true"
  curl -s "$B/204?page=t8-result-lantern&ev=load"; take "t8-search-$n"
  curl -s "$B/204?page=t8-links&ev=click&v=harbor.html&trusted=true"
  curl -s "$B/204?page=t8-harbor&ev=load"; take "t8-links-$n"
done
kill "$SERVER"
check() {
  LBA_GATE_OUT="$SC/$1" LBA_STRANGER_RUNS="$SC/runs" test/gate/bin/gaterun run \
    --table test/acceptance/m5/stranger --step g1 --bin test/gate/bin --record self-t8.md --evidence self-t8
  echo "exit $?"
}
check right                                                # (a)
sed -i '' 's/reef 294/reef 295/' "$SC/runs/t8-list-1.log"
check one-wrong                                            # (b)
sed -i '' 's/reef 294/reef 295/' "$SC/runs/t8-list-2.log"
check two-wrong                                            # (c)
```

What it prints (the run of #511 on 2026-12-08, the tart VM of the author):

- (a) With the sample logs: `PASS gate binaries`, then ten `PASS` lines, one for each row from `PASS S-t8-list-1` to `PASS S-t8-links-2`, and `exit 0`.
- (b) With `reef 295` in `runs/t8-list-1.log`: `FAIL S-t8-list-1: step 2 (check): no report line with {"ev":"answer","form.answer":"reef 294","page":"t8-list"}`, nine `PASS` lines, `FAIL run: 1 rows failed`, and `exit 1`. Nine rows pass and each task has a pass, so this is still a pass of T8 by the bar of part 4.
- (c) With `reef 295` in `runs/t8-list-2.log` too: `FAIL S-t8-list-1` and `FAIL S-t8-list-2` with the same reason, eight `PASS` lines, `FAIL run: 2 rows failed`, and `exit 1`. The task `t8-list` has no pass, so T8 fails.

The script of part 5 on the host, taken from this file, with `/usr/bin/true` in the place of `lba uninstall`:

```sh
[ -n "${SC:-}" ] || SC=$(mktemp -d "${TMPDIR:-/tmp}/lba-stranger-self.XXXXXX")   # a new shell has no $SC
awk '/^cat > "\$OUT\/uninstall.exp"/ { on = 1; next } /^EOF$/ { on = 0 } on' test/acceptance/m5/STRANGER.md \
  | sed 's|^spawn lba uninstall$|spawn /usr/bin/true|' > "$SC/true.exp"
if grep -qx 'spawn /usr/bin/true' "$SC/true.exp"; then
  /usr/bin/expect "$SC/true.exp"; echo "exit $?"
else
  echo "the script has no line 'spawn /usr/bin/true': the spawn line of part 5 changed, so nothing ran"
fi
```

It prints `spawn /usr/bin/true` and `exit 99`: the command ended with no question. The `grep` keeps the check from running `lba uninstall` itself on the host when the `spawn` line of part 5 changes.

## Part 9. Limits

1. The guest has SIP off, an account with a known password, and auto-login, and a stranger does not (research, STE-G8). LBA itself needs no macOS grant (plan D26).
2. The image has `brew`, `node`, `gh`, and `jq` (research, STE-11). No step of a document may use them unless the document names them as a need.
3. No run before S1 shows `uidrive` in a guest that the host does not show (research, STE-G4).
4. The guest is macOS 26, and the host of a stranger can be macOS 27 (research, STE-G9). On macOS 26.6.2 the read of `Local State` from Terminal with no Full Disk Access passed (row K14 of #482), so S1 cannot show state B9.
5. These forms of this recipe have no run before S1: the working folder and `HOME` of `tart exec` (part 2 records both), the form `cd ~` of a command, the session in Terminal of step 5 of the quick start and of the first start of Claude Code, the address of the disk image of Chrome, and `t8_run.sh` in a guest. #511 ran the helper on the host only: its refusal on a computer that is not the guest, and its other lines on a copy with no guard, a stand-in client, and the page server.
6. The S1 run on the VM of the agents. That VM cannot run a tart guest (`kern.hv_support` is 0), so on the word of the person ("force it on this vm", 2026-12-10) S1 ran in its own account, which had Chrome, Claude Code, Go, and a mount of the repository before the first step. The file `vm-deviations.md` of the run folder lists each difference from part 2. Such a run shows the documents and the release from the install to the uninstall, and not the clean computer of the entry of this recipe. It ran the forms of parts 3 to 5, the session in Terminal, and `t8_run.sh` with no guard, and no form of `tart`. The first run (`s1-vm`, 2026-12-10) gave `fail` for one `none` line of the key form of the file panel, and the rerun after PR #640 (`s1-vm2`, 2026-12-11) gave `pass` (`test/acceptance/M5.md`, S1).
