# INV-G: the guest rows of M5

The written script of gate step INV-G (#512; plan AM71, 14.4, and 14.6; epic #516). No gate row on the host runs a release build of the install or of the uninstall (AM2), so the rows KS4, KS6, KS7, KS8, and KS9 run here, in a new tart guest, with the release 0.5.0 of the public repository and the copy of the extension from the release zip. A gate subagent follows this file on the Mac that hosts the guest, makes each click and each key in the guest with `uidrive`, and writes one dated record for each row. The run is a gate step after gate step S1 (plan 14.4): no issue of the board runs it.

The kit is this folder: this file, the row file `inv-g-rows.json`, the runner of the host `inv-g.sh`, and the five call lists of `test/probe` (`inv-pair.json`, `inv-status.json`, `inv-ban.json`, `inv-sandbox.json`, and `inv-session.json`). The texts of each row are those of `inv-g-rows.json`, word for word, and `bash test/acceptance/m5/guest/inv-g.sh --dry-run` checks that. Each row decides the statement of a user document or a release proof, and each record names the issue or the text that its outcome decides.

## What the run needs

- The release 0.5.0 of the public repository `cleotev/browser_agent` (gate step PUB, AM37), with the program and the asset `lba-extension-0.5.0.zip`. The guest reads only the public repository: the quick start from its `main`, and each asset from its release (AM37). The private repository `cleotev/browser_agent-dev` holds this kit, and the guest gets the kit only through the stage folder.
- The Mac that hosts the guest, with `tart`, the cached image `ghcr.io/cirruslabs/macos-tahoe-base:latest`, `swiftc`, Go, and a checkout of the kit at the commit that the record names. Each host command of this file runs from the root of that checkout.
- The internet in the guest, and a computer that is idle and unlocked.
- At most two macOS guests run on one Mac (research, STE-8). `tart list` must show at most one running guest before the clone starts, so stop a third guest first.
- One live run at a time on the host and in the guests (research, STE-20): no scratch Chrome, no gate step, and no client run while INV-G runs.

## Commands, cost, and window

- Command: this file, with `bash test/acceptance/m5/guest/inv-g.sh stage <dir>` (plan 14.4, AM59, AM71, plan 14.6).
- Time and cost: about 60 minutes. The cost is the usage of the gate subagent and one guest place. The run makes no model call through LBA.
- Window: after gate step S1, with the computer idle and unlocked, the internet in the guest, and one live run at a time.

## The stage

The stage is the one folder of the author that the guest sees, and it sees it read-only at `/Volumes/My Shared Files/stage`, the place that the stage of #511 uses. It holds only instruments of the test: no `lba` and no extension. Its layout is that of the stage of #511 (the tools and `pages/`), with two more entries, `guest/` and `no-network.sb`, so one stage can serve both.

```sh
make gate-run-tools                       # runs make gate-tools (uidrive), and builds probe and server
export LBA_GATE_OUT=~/lba-gate-evidence/m5/inv-g-$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$LBA_GATE_OUT"
STAGE=~/lba-inv-g/stage                   # a folder outside the repository
mkdir -p ~/lba-inv-g                      # the verb stage wants the folder above the stage
bash test/acceptance/m5/guest/inv-g.sh stage "$STAGE" > "$LBA_GATE_OUT/stage.txt"; echo "stage exit $?"; cat "$LBA_GATE_OUT/stage.txt"
```

The stage has `uidrive`, `probe`, `server`, `pages/` (a copy of `test/pages`, with `pages/m2/empty.html`), `guest/` (a copy of the five call lists), and `no-network.sb` (a copy of `test/gate/sandbox/no-network.sb` of #493). With no profile file the verb stops and names #493 and row K6 of gate step INV: row KS7 is then `blocked`, and the limit of AM16 stands. The verb refuses a folder in a repository (a folder at or above it with `.git` or `go.mod`) and a folder that holds other entries than those of a stage, and it gives `LBA_GATE_OUT`, the share `out` of the guest, the same repository rule. It prints the commit of the kit, the `tart run` line of the guest with both shares, and the `minos` of `uidrive`: `swiftc` builds for the macOS of the host, so a `uidrive` that the host built on a newer macOS than the guest can refuse to start in the guest (from general knowledge). Then build one for the guest into the stage, and leave `test/gate/bin/uidrive` of the host gates as it is: `swiftc -O -target arm64-apple-macos26.0 -o "$STAGE/uidrive" test/gate/uidrive/main.swift`.

## The guest

A new clone of the base image, as plan D26 has it. The clone costs no download (research, STE-10). The two shares: the stage, read-only, and `out`, the folder `$LBA_GATE_OUT` of the run, where the guest writes each image of a row, as the guest part of #511 does. The `tart run` line is the one that the verb stage printed.

```sh
export LBA_GATE_OUT=~/lba-gate-evidence/m5/inv-g-<UTC>          # the folder of the run
STAGE=~/lba-inv-g/stage                                          # the stage of the part "The stage"
tart clone ghcr.io/cirruslabs/macos-tahoe-base:latest lba-inv-g
nohup tart run --dir=stage:"$STAGE":ro --dir=out:"$LBA_GATE_OUT" lba-inv-g > "$LBA_GATE_OUT/tart-run.log" 2>&1 &
n=0; until tart exec lba-inv-g true 2> /dev/null; do n=$((n + 1)); [ "$n" -lt 60 ] || break; sleep 5; done
tart exec lba-inv-g sw_vers
tart exec lba-inv-g /bin/sh -c 'brew install cliclick && brew install --cask google-chrome'
tart exec lba-inv-g "/Volumes/My Shared Files/stage/uidrive" check
```

`tart run` runs with `nohup`, so the guest outlives the host command that starts it, and the loop waits for the guest agent, at most 5 minutes. `uidrive check` must print `accessibility=true`, `screen_recording=true`, and `screen_locked=false` (research, STE-5), and the record keeps its line `default_browser=`. The guest has SIP off, so `uidrive` has its grants with no person. LBA needs no macOS grant, so this does not change the product (D26). The syntax of `--dir` with `:ro` and the cask are from general knowledge: the dry run does not prove them. If `brew` is not on the path of `tart exec`, use `/opt/homebrew/bin/brew`. If #511 is merged, use the guest part of `test/acceptance/m5/STRANGER.md` for these steps.

From here on, each command in the guest goes through the verb `guest` of `inv-g.sh` (the helper `G` of the part "The helpers": define the helpers first). The verb runs only where `tart` is, and `tart exec` reaches only a guest. In the guest it first checks that the guest is the new guest of INV-G: the stage of INV-G is at `/Volumes/My Shared Files/stage`, the share `out` is there, and the guest has no other share (and, as a second line of defense, `hw.model` starts with `VirtualMac`). Else it prints one line and exits 1, so no step of a row runs on the guest of the agents or on another guest with a repository share.

```sh
G 'sw_vers; sysctl -n hw.model; csrutil status; ls "/Volumes/My Shared Files"' | tee "$LBA_GATE_OUT/guest.txt"
G 'ls -d ~/.local/bin/lba "$HOME/Library/Application Support/lba" "$HOME/Library/Application Support/Google/Chrome" 2>&1' >> "$LBA_GATE_OUT/guest.txt"
```

The second line must print "No such file or directory" for each path: the guest is new.

## The helpers

Each shell of the subagent is new, so each host command starts with these lines, from the root of the checkout, with the `LBA_GATE_OUT` of the run:

```sh
export LBA_GATE_OUT=~/lba-gate-evidence/m5/inv-g-<UTC>          # the folder of the run
O="/Volumes/My Shared Files/out"
G() { local line=$1; shift; bash test/acceptance/m5/guest/inv-g.sh guest lba-inv-g /bin/zsh -c "$line" inv-g "$@"; }
U() { G 'v=$1; shift; "$S/uidrive" "$v" "$P" "$@"' "$@"; }
W() { G 'end=$((SECONDS + 40)) seen= out=
while (( SECONDS < end )); do
  out=$("$S/uidrive" list "$P" --role AXButton --name "$1" 2> /dev/null) && break; out=
  if pgrep -f "$S/probe --client-name inv-g" > /dev/null; then seen=1; elif [ -n "$seen" ]; then break; fi
done
[ -n "$out" ] || exit 4
print -r -- "$out"
"$S/uidrive" shot "$P" "$O/$2.png" > /dev/null 2>&1
sleep 0.6
"$S/uidrive" click-on "$P" --role AXButton --name "$1"; rc=$?
[ "$rc" != 5 ] || { "$S/uidrive" click-on "$P" --role AXButton --name "$1" --index 0; rc=$?; }
[ "$rc" != 3 ] || { "$S/uidrive" activate "$P"; "$S/uidrive" click-on "$P" --role AXButton --name "$1"; rc=$?; }
exit $rc' "$1" "$2"; }
PROBE() { G '"$S/probe" --client-name inv-g --calls "$S/guest/$1" -- ~/.local/bin/lba mcp' "$1" > "$LBA_GATE_OUT/$2.jsonl" 2>> "$LBA_GATE_OUT/probe.err"; }
PAIR() { PROBE inv-pair.json "$1-pair" & local p=$!; W Confirm "$1-bind"; echo "bind prompt: exit $? (4: none)"; W "Always allow" "$1-site"; echo "site prompt: exit $? (4: none)"; wait $p; echo "probe exit $?"; }
START() { G 'open -a "Google Chrome"; for i in {1..20}; do pgrep -x "Google Chrome" > /dev/null && { sleep 5; exit 0; }; sleep 1; done; echo "Chrome did not start"; exit 1'; }
QUIT() { G '"$S/uidrive" press "$P" --menu --role AXMenuItem --name Quit; for i in {1..20}; do /bin/ps -p "$P" > /dev/null || exit 0; sleep 1; done; echo "Chrome still runs"; exit 1'; }
EXTPAGE() { G 'u() { "$S/uidrive" "$1" "$P" "${@:2}"; }; u activate; u key cmd+n; sleep 2; u activate; u type chrome://extensions; u key return; sleep 3'; }
LOAD() { G 'u() { "$S/uidrive" "$1" "$P" "${@:2}"; }; u click-on --role AXButton --name "Load unpacked"; sleep 3; u key cmd+shift+g; sleep 1; u type "~/lba-extension"; u key return; sleep 2; u press --role AXButton --name Select
end=$((SECONDS + 20)); until u list --contains agmbedgicndepfbaimjnlidgbflgijio; do (( SECONDS < end )) || exit 4; done'; }
REG() { G 'R="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json"; jq -r .path "$R"; shasum -a 256 "$R"'; }
```

- `G '<line>' [<args>]` runs one line of zsh in the guest, in its home folder. In the line, `$S` is the stage, `$O` the share `out`, and `$P` the pid of Chrome in the guest at the start of the line (empty when Chrome does not run). A `~` in the line is the home of the guest, because the line is in single quotes on the host.
- `U <verb> <args>` runs one `uidrive` command on the pid of Chrome: `U list --role AXButton`, `U click-on --role AXButton --name Confirm`, `U key cmd+n`. A button of a web page or of an LBA prompt takes `click-on`, and a control of the own window of Chrome takes `press` (`test/gate/README.md`, "Press and click"). `uidrive check` takes no pid: `G '"$S/uidrive" check'`.
- `W <button> <image>` waits for a button of Chrome for at most 40 s, and stops early when the `probe` of the step has ended, because a prompt shows only while a call waits. Then it prints the button, takes the image `$O/<image>.png`, waits 0.6 s (a prompt takes no click in its first 500 ms, `PRESS_DELAY_MS` of `extension/src/prompt_view.ts`), and clicks it. As `cc2_click` of `test/acceptance/m1_chrome.sh`, it clicks match 0 after exit 5 (two matches), and it activates Chrome and clicks again after exit 3 (the focus guard). It exits 4 when the button did not show.
- `PROBE <list> <name>` is a `probe` call: `"$S/probe" --client-name inv-g --calls "$S/guest/<list>" -- ~/.local/bin/lba mcp`. It writes one JSON line for each step (`test/README.md`, "`test/probe`") to `$LBA_GATE_OUT/<name>.jsonl`, and its stderr to `$LBA_GATE_OUT/probe.err`, so `jq` reads each `.jsonl` file.
- `PAIR <id>` runs `inv-pair.json` as `<id>-pair`, clicks "Confirm" in the bind prompt and "Always allow" in the site prompt when they show (`W`, with the images `<id>-bind` and `<id>-site`), and prints for each whether it showed.
- `START` starts Chrome as a person does (`open -a` with the name of the app, no flag).
- `QUIT` ends Chrome with the first item of its app menu whose name starts with the word of the helper, as `test/acceptance/m1_lifecycle.sh` does. No helper names the app and that word on one line, because `TestRepoHasNoBannedLine` (`test/gate/static_test.go`) refuses such a line.
- `EXTPAGE` opens `chrome://extensions` in a new window, so that no key reaches a tab of the agent. `LOAD` loads `~/lba-extension` with "Load unpacked" through the file panel (`cmd+shift+g`, the path, `return`, then "Select"; `test/gate/README.md`, "Preflight", has the facts of the file panel), and then waits at most 20 s for the ID on the page and prints it, or exits 4. Each is one command in the guest. `REG` prints the `path` of the registration file and its SHA-256.
- The page server: `"$S/server" --addr 127.0.0.1:8765 --pages "$S/pages" --log ~/inv-server.log`, in the guest.
- Each image goes to `$O/<id>-<name>.png`, which is `$LBA_GATE_OUT/<id>-<name>.png` on the host, and each `uidrive list` of a row to `$LBA_GATE_OUT/<id>-<name>.ax.txt`.

## The program

The one command of the quick start, `README.md` on `main` of the public repository `cleotev/browser_agent` (#505, AM37). The subagent records the commit of `main` and gets the README on the host:

```sh
C=$(git ls-remote https://github.com/cleotev/browser_agent refs/heads/main | cut -f1); echo "$C" > "$LBA_GATE_OUT/public-main.txt"
curl -fsSL "https://raw.githubusercontent.com/cleotev/browser_agent/$C/README.md" -o "$LBA_GATE_OUT/README.md"
```

The command of step 1 of the part "Quick start" pipes `install.sh` of the release to `sh`. In the README of #505 it is `curl -fsSL https://github.com/cleotev/browser_agent/releases/latest/download/install.sh | sh`. If the README of the public `main` has another command, the README wins, and the record names it. It runs in the guest: it is the release build, which plan AM2 allows only in a guest. The guest reads nothing from `cleotev/browser_agent-dev`.

```sh
G '<the command of the quick start>; echo "exit $?"' 2>&1 | tee "$LBA_GATE_OUT/install-1.txt"
G '~/.local/bin/lba version; ~/.local/bin/lba doctor' 2>&1 | tee "$LBA_GATE_OUT/program.txt"
```

Record the lines that `install.sh` prints (contract S13) and the output of `lba version`. `lba doctor` here has a fault for the extension, which is not loaded yet. The kit names the program by its full path, `~/.local/bin/lba`, so the PATH line that `install.sh` prints is no step of this run.

## The extension

The copy from the release zip, loaded with "Load unpacked" by real clicks through `uidrive` (AM65, AM71). It is no policy install: the rules below.

```sh
G 'curl -fsSLO https://github.com/cleotev/browser_agent/releases/download/v0.5.0/lba-extension-0.5.0.zip && shasum -a 256 lba-extension-0.5.0.zip && unzip -q lba-extension-0.5.0.zip -d ~/lba-extension && jq -r "has(\"key\")" ~/lba-extension/manifest.json' | tee "$LBA_GATE_OUT/extension.txt"
START
```

The zip comes from the tag address of the public release (AM37). Its manifest keeps `key`, so `jq` prints `true`, and the unpacked copy has the ID `agmbedgicndepfbaimjnlidgbflgijio` (AM66, AM67). Compare the SHA-256 with the record of gate step REL in `test/acceptance/M5.md`.

At the first start of Chrome, macOS can ask whether to open Google Chrome, an app from the internet: press "Open" in that dialog through `uidrive` (`G '"$S/uidrive" press "$(pgrep -x CoreServicesUIAgent)" --role AXButton --name Open'`). Chrome can show screens of its first run. Answer each with the button that adds nothing (such as "Don't sign in", "Skip", or "No thanks"), through `U list` and `U click-on`, and write each screen and its button in `$LBA_GATE_OUT/first-run.txt`. Leave the default browser as it is.

```sh
EXTPAGE
U list --name "Developer mode" | tee "$LBA_GATE_OUT/devmode.ax.txt"      # the role of the switch
U click-on --role AXCheckBox --name "Developer mode"                      # turn "Developer mode" on
LOAD | tee "$LBA_GATE_OUT/load.ax.txt"
U shot "$O/load-card.png"
```

On `chrome://extensions`, turn on "Developer mode", click "Load unpacked", and give the path of `~/lba-extension` through the file panel (step 3 of the quick start). The card must show the ID `agmbedgicndepfbaimjnlidgbflgijio`: the last line of `LOAD` lists it, else stop the run.

Then pin the LBA icon and check the install, as step 3 of the quick start says: press the Extensions icon of the toolbar (`U press --role AXPopUpButton --name Extensions`), read `U list --contains "Local Browser Agent" > "$LBA_GATE_OUT/pin.ax.txt"`, and press the pin control of the row of Local Browser Agent that the list shows. The side panel then opens with `U press --role AXPopUpButton --name "Local Browser Agent"`, the route of the gate runner (`toolbar` in `test/gate/gaterun/ui.go`). Write the roles and names that worked in `$LBA_GATE_OUT/first-run.txt`. Then `G '~/.local/bin/lba doctor' > "$LBA_GATE_OUT/doctor-0.txt" 2>&1`: the quick start says that no line starts with `fault`. A line that does goes in the record of KS8, which reads `lba doctor` at each point.

## The first call

```sh
G 'nohup "$S/server" --addr 127.0.0.1:8765 --pages "$S/pages" --log ~/inv-server.log > ~/inv-server.err 2>&1 < /dev/null &'
G 'sleep 1; curl -fsS -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8765/m2/empty.html'    # 200
PAIR first
```

`inv-pair.json` calls `browser_launch`, and the script clicks "Confirm" in the bind prompt with `uidrive click-on` (`W`). The prompt can take 15 s to show (spec section 7, item 7.3). The last call of the list is the one `tab_open` on `127.0.0.1:8765`, of `http://127.0.0.1:8765/m2/empty.html`. The first time, it opens the site prompt, and the script clicks "Always allow". If the page server does not answer 200, the guest ended it with the command of `G`: start the same server line as a host job that stays (`G '"$S/server" ...' &` with the background run of the shell tool), and write that in the record.

## The run order

Run order: KS4, KS6, KS7, KS8, KS9.

KS4 ends with the copy loaded again and paired, which is the state that KS6 needs. KS6 leaves the state that KS7 needs, KS7 the state that KS8 needs, and KS8 the state that KS9 needs. KS9 is last, because it disturbs the copy. After KS9 the run ends: quit Chrome, then run `tart stop lba-inv-g`.

## KS4: The removal of the unpacked extension on the Extensions page

Owners: #506, #507. Run order: 1 of 5. Research CIC-G6.

**Question.** What does the removal of the unpacked extension with "Remove" on `chrome://extensions` remove from `chrome.storage.local`, from the profile files, and from the disk, and does a copy of the same folder that is loaded again get a new bind prompt and a new site prompt?

**Research.** CIC-G6: whether an uninstall of the extension removes `chrome.storage.local` (`browser_id`, `site_always`, `category_allow`) is Chrome behavior, and the repository has no record of it. Row K10 of gate step INV found the store of `chrome.storage.local` in `Default/Local Extension Settings/<ID>/`, with 5 files. Row K12 of INV found the entry `extensions.settings.<ID>` of an unpacked copy in `Default/Secure Preferences` and not in `Default/Preferences`, and after a removal on `chrome://extensions` the entry was `{}` with no `path`. Plan W7 (14.6): KS4 also loads the folder again and records the bind prompt and the site prompt.

**Before.** The copy from the zip, loaded from `~/lba-extension` and paired, with a saved "Always allow" answer for `127.0.0.1:8765` from the first call, and the page server.

**Steps.** The places: `PLACES` lists `Default/Local Extension Settings/<id>/` of the Chrome data folder and the keys of LBA in its files, the folder `~/lba-extension`, the entry of the ID in `Default/Secure Preferences` and in `Default/Preferences` with `jq`, and `~/Library/Application Support/lba/pairing.json`. Define it with the helpers:

```sh
PLACES() { G 'X=agmbedgicndepfbaimjnlidgbflgijio; C="$HOME/Library/Application Support/Google/Chrome/Default"
echo "== Default/Local Extension Settings/$X"; ls -la "$C/Local Extension Settings/$X" 2>&1
echo "== the keys of LBA in its files"; find "$C/Local Extension Settings/$X" -type f \( -name "*.log" -o -name "*.ldb" \) -exec cat {} + 2>/dev/null | grep -a -o -E "browser_id|site_always|category_allow" | sort | uniq -c
echo "== ~/lba-extension"; ls -la ~/lba-extension 2>&1 | head -n 6
for f in "Secure Preferences" Preferences; do echo "== Default/$f"; jq -c --arg x "$X" ".extensions.settings[\$x] // \"no entry\" | if type == \"object\" then {keys: (keys | length), path, location, state} else . end" "$C/$f" 2>&1; done
echo "== pairing.json"; cat "$HOME/Library/Application Support/lba/pairing.json" 2>&1; echo'; }
```

1. `PLACES > "$LBA_GATE_OUT/KS4-before.txt"`.
2. `EXTPAGE`, then `U list --role AXButton --name Remove > "$LBA_GATE_OUT/KS4-remove.ax.txt"` (one row for the one extension of the profile) and `U click-on --role AXButton --name Remove`. Chrome asks to confirm, with a button "Remove" of its own, and the page keeps its button, so the list has one row more (record K12 of INV). `U windows > "$LBA_GATE_OUT/KS4-windows.txt"`, `U list --role AXButton --name Remove > "$LBA_GATE_OUT/KS4-question.ax.txt"`, and the image of the dialog: `U shot "$O/KS4-remove-dialog.png" <the id of the new window>`. Then confirm: `U press --role AXButton --name Remove --index <n>`, where `<n>` is the row of the least depth, the button of the question.
3. Wait 10 s, then `PLACES > "$LBA_GATE_OUT/KS4-after.txt"`.
4. The second half: on the same page, `LOAD | tee "$LBA_GATE_OUT/KS4-load.ax.txt"`: "Load unpacked" with the path of `~/lba-extension` again. The card must have the ID `agmbedgicndepfbaimjnlidgbflgijio`.
5. Run `inv-pair.json`, which ends with the one `tab_open` on `127.0.0.1:8765`, and record if the bind prompt and the site prompt show. Save an "Always allow" answer:
   ```sh
   PAIR KS4
   PLACES > "$LBA_GATE_OUT/KS4-end.txt"
   ```

**Expected.**
- Chrome removes the folder `Default/Local Extension Settings/agmbedgicndepfbaimjnlidgbflgijio` with the extension (from general knowledge, not from a run).
- Chrome does not remove the folder `~/lba-extension` (from general knowledge, not from a run).
- The entry `extensions.settings.agmbedgicndepfbaimjnlidgbflgijio` of `Default/Secure Preferences` has no `path` after the removal, as row K12 of INV found on a scratch Chrome.
- `pairing.json` of the program still has the old record.
- A copy of the same folder that is loaded again has the ID `agmbedgicndepfbaimjnlidgbflgijio`. It gets the bind prompt again, because it has a new `browser_id`, and the site prompt again, because `site_always` is gone (from general knowledge, not from a run).

**Record.** `bash test/acceptance/m5/guest/inv-g.sh record KS4 <status> "<text>"`, with the text `settings_before=<the files and the keys of Local Extension Settings/<id>>; settings_after=<the same after the removal>; folder_after=<~/lba-extension after the removal>; prefs_after=<the entry in Secure Preferences and in Preferences after the removal>; pairing_after=<pairing.json after the removal>; dialog=<the texts and the buttons of the question of Chrome, image KS4-remove-dialog.png>; reload_id=<the ID of the card after Load unpacked>; bind_prompt=<shown or not, image KS4-bind.png>; site_prompt=<shown or not, image KS4-site.png>; pairing_end=<pairing.json at the end>`.

**Decides.**
- `verified`. As expected: The record is the proof of the statement of `docs/user/UNINSTALL.md`, part "3. Remove the extension" (#506), and of the same statement of `docs/user/PRIVACY.md` (#507, contract E5) (AM56).
- `failed`. A stored value stays after the removal: To the person. The gate files a defect issue with the label `found-by:UC10`, which corrects both statements (AM71), and a new issue through Phase 5.5 adds the step that removes the value.
- `failed`. Each other record that differs from one of the two statements: The gate files the same defect issue with the label `found-by:UC10`, and that issue corrects the statement.

**After the row.** The guest has the copy from the zip, loaded again and paired, with a saved "Always allow" answer for `127.0.0.1:8765`, and the page server. KS6, KS7, KS8, and KS9 use it.

## KS6: A tool ban from an organization `policy.md` that root owns

Owners: #491, #502. Run order: 2 of 5. Plan AM15, claim CC5.

**Question.** Does the release build obey a tool ban of an organization `policy.md` that root owns (AM15, claim CC5)?

**Research.** On the host an organization file is never accepted (spec 17.4, Policy files, item 12), so the host rows `CC5-min` and `CC5-full` of #502 use the user file and the source `user` (AM15). The file is `/Library/Application Support/lba/policy.md` (`orgPolicyFile` in `internal/paths/paths.go`), and `orgRule` of `internal/policy/file.go` wants the owner root for the file and for its folder, no group or other write bit, and no link. The base image has `sudo` with no password (research, STE-6). The section `## Block tools` is contract S15 (AM10).

**Before.** The copy from the zip, paired, with the saved "Always allow" answer for `127.0.0.1:8765`, the page server, and no file `/Library/Application Support/lba/policy.md`.

**Steps.** The file: the path `/Library/Application Support/lba/policy.md`, the owner `root:wheel` for the folder and for the file, the mode 0755 for the folder, and the mode 0644 for the file, with the two lines `## Block tools` and `- navigate`.

1. `G 'ls -ld "/Library/Application Support/lba" 2>&1' > "$LBA_GATE_OUT/KS6-before.txt"`: "No such file or directory".
2. Make the folder and the file with `sudo` in the guest:
   ```sh
   G 'L="/Library/Application Support/lba"; sudo -n /bin/mkdir "$L" && printf "## Block tools\n- navigate\n" | sudo -n /usr/bin/tee "$L/policy.md" > /dev/null && sudo -n /usr/sbin/chown root:wheel "$L" "$L/policy.md" && sudo -n /bin/chmod 0755 "$L" && sudo -n /bin/chmod 0644 "$L/policy.md" && /usr/bin/stat -f "%Su:%Sg %Lp %N" "$L" "$L/policy.md" && cat "$L/policy.md"' | tee "$LBA_GATE_OUT/KS6-file.txt"
   ```
3. A new client session with `inv-ban.json`: `tools/list`, `browser_status`, a `tab_open` on the page server, and a `navigate` of that tab to `http://127.0.0.1:8765/m2/empty.html?ks6=1`. Then read the server log:
   ```sh
   PROBE inv-ban.json KS6-ban; echo "probe exit $?"
   jq -r 'select(.kind == "method") | .raw | fromjson | .result.tools | map(.name) | join(" ")' "$LBA_GATE_OUT/KS6-ban.jsonl"
   jq -r 'select(.kind == "call") | "\(.name): \(.text)"' "$LBA_GATE_OUT/KS6-ban.jsonl"
   G 'grep -c "ks6=1" ~/inv-server.log'                      # 0
   ```
4. Remove the file and the folder with `sudo rm`, and run `tools/list` in a new session (`inv-status.json` has it):
   ```sh
   G 'L="/Library/Application Support/lba"; sudo -n /bin/rm "$L/policy.md" && sudo -n /bin/rmdir "$L" && ls -ld "$L" 2>&1'
   PROBE inv-status.json KS6-after; echo "probe exit $?"
   ```

**Expected.**
- The tool list of the session has no `navigate`.
- `browser_status` shows `organization_policy` `ok` and `organization_policy_tools` 1.
- The `navigate` call returns `tool_blocked` with the message "the tool navigate is blocked", the fix "Ask the user. A policy blocks this tool.", and the source `organization`.
- The server log has no request with `ks6=1`.
- After the removal of the file, the tool list of a new session has `navigate` again.

**Record.** `bash test/acceptance/m5/guest/inv-g.sh record KS6 <status> "<text>"`, with the text `file=<the owner, the mode, and the lines of the folder and of the file>; tools=<navigate in the tool list or not, and the count of the tools>; status=<organization_policy and organization_policy_tools of browser_status>; navigate=<the code, the message, the fix, and the source of the reply>; log=<the count of the lines with ks6=1 in the server log>; after=<navigate in the tool list after the removal, or not>`.

**Decides.**
- `verified`. As expected: The record is the release proof of the source `organization` of CC5 (UC20).
- `failed`. The tool is in the list, the call loads the page, the source is `user`, or `browser_status` reports the file as unsafe: To the person, and a new issue through Phase 5.5 for #491.
- `failed`. A record that differs from a statement of a user document: The gate files a defect issue with the label `found-by:UC20`, and that issue corrects the statement (AM56, AM71).

**After the row.** The guest is as before the row: the copy from the zip, paired, with the saved "Always allow" answer, the page server, and no organization file. It is the entry state of KS7.

## KS7: A session under `sandbox-exec` with the profile of #493

Owners: #493, #504. Run order: 3 of 5. Plan AM16, D17, claim CC7.

**Question.** Does a session of the release build run under `sandbox-exec` with the profile `no-network.sb` of #493, and does the same profile end a program that does connect (AM16, D17, claim CC7)?

**Research.** A plain deny rule of `sandbox-exec` writes no line that `log show` finds, so the profile ends a process at a denied network operation, and a control step shows that it ends a program that does connect (AM16). Row K6 of gate step INV ran a session of the `lbatest` build under the profile: each call passed, the pids of the daemon and of the host stayed, `nc` under the profile exited with 137, and `nc` with no profile with 0. The host rows `A14-sandbox` (#493) and `CC7-session` (#504) use the `lbatest` build (AM2). A daemon under the profile would start Chrome under it, so the call list has no `browser_launch` (`test/gate/README.md`, "The sandbox profiles").

**Before.** The copy from the zip, paired, the page server, and the profile `no-network.sb` of the stage (the file `test/gate/sandbox/no-network.sb` of #493). If row K6 of INV failed, #493 made no profile: the row is `blocked`, and the limit of AM16 stands.

**Steps.**

1. The control first, under the profile and with no profile:
   ```sh
   G '/usr/bin/sandbox-exec -f "$S/no-network.sb" /usr/bin/nc -z -w 2 127.0.0.1 8765; echo "control exit $?"; /usr/bin/nc -z -w 2 127.0.0.1 8765; echo "plain exit $?"' | tee "$LBA_GATE_OUT/KS7-control.txt"
   ```
2. `QUIT`. Write the wrapper `~/inv-host.sh` with mode 0755 (`#!/bin/sh`, then `exec /usr/bin/sandbox-exec -f "<profile>" "$HOME/.local/bin/lba" "$@"`), and put its path in the `path` of the registration file with `jq`:
   ```sh
   REG > "$LBA_GATE_OUT/KS7-reg-before.txt"
   G 'R="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json"; printf "#!/bin/sh\nexec /usr/bin/sandbox-exec -f \"%s\" \"\$HOME/.local/bin/lba\" \"\$@\"\n" "$S/no-network.sb" > ~/inv-host.sh && chmod 0755 ~/inv-host.sh && cat ~/inv-host.sh && jq --arg p "$HOME/inv-host.sh" ".path = \$p" "$R" > "$R.inv" && mv "$R.inv" "$R" && jq -r .path "$R"' | tee "$LBA_GATE_OUT/KS7-wrapper.txt"
   ```
3. `START`. Then the session, with the daemon under the profile, and the pid of the host before the first call and after the last:
   ```sh
   G 'pgrep -fl "lba chrome-extension://"' > "$LBA_GATE_OUT/KS7-host-before.txt"
   G '"$S/probe" --client-name inv-g --calls "$S/guest/inv-sandbox.json" -- /usr/bin/sandbox-exec -f "$S/no-network.sb" ~/.local/bin/lba mcp' > "$LBA_GATE_OUT/KS7-sandbox.jsonl" 2>> "$LBA_GATE_OUT/probe.err"; echo "probe exit $?"
   G 'pgrep -fl "lba chrome-extension://"' > "$LBA_GATE_OUT/KS7-host-after.txt"
   ```
   The list calls `browser_status`, `tab_open` on the page server, `navigate` to a second loopback page (`http://127.0.0.1:8765/m2/buttons.html`), `read_page`, and `browser_status` again. The host runs through the wrapper, because the registration file names it and the session works. When `xcode-select -p` exits 0 in the guest, also check the host as the row `CC7-session` does: `G 'for p in $(pgrep -f "lba chrome-extension://"); do /usr/bin/python3 -I -c "import ctypes, sys; sys.exit(0 if ctypes.CDLL(None).sandbox_check(int(sys.argv[1]), None, 0) == 1 else 1)" "$p"; echo "host $p under a sandbox: exit $?"; done'`.
4. Then run `lba register`, so that the registration file names the program again (contract E8), and quit Chrome:
   ```sh
   G '~/.local/bin/lba register' 2>&1 | tee "$LBA_GATE_OUT/KS7-register.txt"
   REG > "$LBA_GATE_OUT/KS7-reg-after.txt"
   QUIT
   ```

**Expected.**
- The `nc` under the profile exits with code 137, and the plain `nc` exits with code 0.
- Each call of `inv-sandbox.json` passes, with the daemon and the host under the profile.
- No `lba` process ends: the last `browser_status` passes, `probe` reports no `child_exit`, and the pid of the host is the same before the first call and after the last.

**Record.** `bash test/acceptance/m5/guest/inv-g.sh record KS7 <status> "<text>"`, with the text `control=<the exit code of nc under the profile and with no profile>; wrapper=<the path of the registration file during the session>; session=<the reply of each call of inv-sandbox.json>; pids=<the pid of the host before the first call and after the last, and the end line of probe>; sandbox_check=<the result of the check of the host, or that the guest has no python3>; register=<the path of the registration file after lba register>`.

**Decides.**
- `verified`. As expected: The record is the release proof of CC7 (UC12).
- `failed`. A call that fails only under the profile, or an `lba` process that ends: To the person, and a new issue through Phase 5.5 for #493.
- `blocked`. A control that does not exit with 137: The profile proves nothing in the guest, so the row is `blocked` with that fact, to the person.
- `blocked`. Row K6 of INV failed, so #493 made no profile: The row is `blocked`, and the limit of AM16 stands, to the person.
- `failed`. A record that differs from a statement of a user document: The gate files a defect issue with the label `found-by:UC12`, and that issue corrects the statement (AM56, AM71).

**After the row.** The guest has the copy from the zip, paired, the program 0.5.0, a registration file that names `~/.local/bin/lba`, and no Chrome. It is the entry state of KS8.

## KS8: A second run of the install command with the same version 0.5.0, and then the upgrade steps of the copy from the zip

Owners: #489, #500, #505, #507. Run order: 4 of 5. Plan AM17, AM68, AM70, and AM71, plan 14.6, claim CC3, contract E6, research TMS-23.

**Question.** Does a second run of the install command on the release build, with the same version 0.5.0, exit with code 0, leave the registration file as it is, and leave a next session that works? Do the upgrade steps of the README for the copy from the zip, with the same version, keep the bind and the saved answers, and leave an empty session state (AM17, AM68, AM70, AM71, plan 14.6, claim CC3, contract E6)?

**Research.** The proof of a version change is CC3 on the host (the row `CC3-upgrade` of #500, with the gate archives 0.5.0 and 0.5.1 of #481 and the `lbatest` build, AM2). Contract E6: the rename of `install.sh` leaves the old program open for each process that runs it, a new client session starts the new daemon, and the host stays old until Chrome starts again. TMS-23: a reload of the extension empties `chrome.storage.session`, which holds the Stop state, each `session` answer, the grants, and each `ask_each` mode, and `chrome.storage.local` holds `browser_id` and `site_always`. Chrome never updates an unpacked copy (contract E12, AM68), so the part "Upgrade" of the README is the one upgrade path of the extension, and it has no other run in M5 (plan W3).

**Before.** The state after KS7: the copy from the zip, paired, the program 0.5.0, a registration file that names `~/.local/bin/lba`, and, after a start of Chrome, Chrome with a host of 0.5.0.

**Steps.** The first half (the program):

1. `START`. Note the `path` of the registration file, the SHA-256 of the file (`shasum -a 256`), and the output of `lba version`: `REG > "$LBA_GATE_OUT/KS8-reg-before.txt"; G '~/.local/bin/lba version' >> "$LBA_GATE_OUT/KS8-reg-before.txt"`.
2. In one host command: start one `probe` with `inv-session.json` and let its first two calls pass, a `browser_status` and a `tab_open` on the page server: this is the live session. Run the one command of the quick start of release 0.5.0 in the guest, a second time, and record its lines and its exit code. Then let the next `browser_status` of the live session go: make the file `~/inv-tick-01` of its `wait_file` step. The list names the file `inv-tick-01`, because `probe` does not expand `~`, and `G` runs the probe in the home folder of the guest.
   ```sh
   G 'rm -f ~/inv-tick-01'
   PROBE inv-session.json KS8-session & p=$!
   for i in $(seq 120); do grep -q '"status":"waiting"' "$LBA_GATE_OUT/KS8-session.jsonl" && break; sleep 1; done
   grep -q '"status":"waiting"' "$LBA_GATE_OUT/KS8-session.jsonl" || echo "the live session did not reach its wait_file step: stop the row, it is blocked"
   G '<the command of the quick start>; echo "exit $?"' 2>&1 | tee "$LBA_GATE_OUT/KS8-install-2.txt"
   G 'touch ~/inv-tick-01'
   wait $p; echo "live session: probe exit $?"
   ```
3. Run `lba version`, `lba doctor`, and `inv-status.json` in a new session, and read the `path` of the registration file and the SHA-256 of the file:
   ```sh
   G '~/.local/bin/lba version; ~/.local/bin/lba doctor' 2>&1 | tee "$LBA_GATE_OUT/KS8-doctor-1.txt"
   PROBE inv-status.json KS8-status-1
   REG > "$LBA_GATE_OUT/KS8-reg-after.txt"
   ```
4. Quit Chrome, start it, and run `inv-status.json` and `lba doctor` again: `QUIT; START; PROBE inv-status.json KS8-status-2; G '~/.local/bin/lba doctor' > "$LBA_GATE_OUT/KS8-doctor-2.txt" 2>&1`.

The second half (the extension):

5. The three commands of the README part "Upgrade" for the copy from the zip (#505), with the same version 0.5.0. If the README has other commands, the README wins, and the record names them:
   ```sh
   G 'curl -fsSLO https://github.com/cleotev/browser_agent/releases/download/v0.5.0/lba-extension-0.5.0.zip && rm -r ~/lba-extension && unzip lba-extension-0.5.0.zip -d ~/lba-extension; echo "exit $?"' 2>&1 | tee "$LBA_GATE_OUT/KS8-upgrade.txt"
   ```
6. Press Stop in the panel through `uidrive`: open the side panel by the route of "The extension", then `U list --role AXButton --name "Stop agent" > "$LBA_GATE_OUT/KS8-panel.ax.txt"` and `U click-on --role AXButton --name "Stop agent"`. Run `inv-status.json`, and record `stopped` of its `browser_status`: `PROBE inv-status.json KS8-stopped`. The key `stopped` is in the result only while Stop is set, with the value `true` (the fixture `success_browser_status_stopped.json`).
7. Press the reload control of the LBA card on `chrome://extensions` one time, through `uidrive`. The toolbar of the window has a button "Reload" too, so the list has two rows, and the control of the card is the row of the greatest depth (`reload_rows` of `test/acceptance/m1_lifecycle.sh`):
   ```sh
   EXTPAGE
   U list --role AXButton --name Reload | tee "$LBA_GATE_OUT/KS8-reload.ax.txt"
   U click-on --role AXButton --name Reload --index <n>       # <n>: the row of the greatest depth
   sleep 5
   ```
8. Then run `inv-status.json`, and then `inv-pair.json`:
   ```sh
   PROBE inv-status.json KS8-reloaded
   PAIR KS8
   ```
   Record: the extension connects again with no new bind prompt, or it asks again; the saved "Always allow" answer of `127.0.0.1:8765` stays, so that the `tab_open` passes with no site prompt, or it does not; and the session state is empty after the reload, so that the Stop that was set before the reload is gone, or it is not.

**Expected.**
- The second run of the install command exits with code 0 and prints version 0.5.0, and `lba version` prints 0.5.0.
- The live session still works: its `browser_status` after the install passes.
- A new session works, and its `browser_status` shows `lba_version` `0.5.0` and `host_version` `0.5.0`.
- After a new start of Chrome, `host_version` is `0.5.0`.
- `lba doctor` prints no fault at each point.
- The registration file does not change: its `path` and its SHA-256 are the same before and after.
- The reloaded copy has the same ID, so no new bind prompt shows (from general knowledge of Chrome and research TMS-23, not from a run).
- The saved "Always allow" answer of `127.0.0.1:8765` stays, so the `tab_open` of `inv-pair.json` passes with no site prompt (from general knowledge of Chrome and research TMS-23, not from a run).
- The session state is empty after the reload: `stopped` of `browser_status` is true before the reload and false after it (from general knowledge of Chrome and research TMS-23, not from a run).

**Record.** `bash test/acceptance/m5/guest/inv-g.sh record KS8 <status> "<text>"`, with the text `install=<the exit code and the lines of the second run>; version=<lba version>; live=<the reply of the browser_status of the live session after the install>; new_session=<lba_version and host_version of the new session>; restart=<host_version after the new start of Chrome>; doctor=<the fault lines of lba doctor at each point, or none>; registration=<the path and the SHA-256 before and after>; upgrade=<the exit code of the three commands>; stopped_before=<stopped of browser_status before the reload>; stopped_after=<stopped after the reload>; bind_prompt=<shown or not>; site_prompt=<shown or not>`.

**Decides.**
- `verified`. As expected, the first half: The record is the release proof of CC3 (UC7) for a second run with the same version. The proof of a version change is CC3 on the host (#500), and the first later release repeats KS8 with its new version (the part "A later release" of `docs/RELEASE.md`, #484).
- `failed`. A new session with `no_browser`, a registration file that changed or that names a path that is gone, or a fault of `lba doctor`: The gate files a defect issue with the label `found-by:UC7` (AM56, AM71).
- `failed`. A record that differs from a statement of a user document on the upgrade (the part "Upgrade" of `README.md`, #505, and the version parts of `docs/user/FAULTS.md`, #506): The gate files the same defect issue with the label `found-by:UC7`, and that issue corrects the statement.
- `verified`. As expected, the second half: The record is the proof of the statements of the part "Upgrade" of `README.md` (#505) and of `docs/user/LIMITS.md`, "What ends when the extension updates or Chrome starts again" (#507) (AM56).
- `failed`. A record of the second half that differs: The gate files a defect issue with the label `found-by:UC7`, and that issue corrects the statement (plan 14.6).

**After the row.** The guest has the copy from the zip, loaded again by the reload and paired, with "Developer mode" on and with no Stop set, and the program 0.5.0. If the Stop stayed after the reload, click "Resume agent" in the panel first (`U click-on --role AXButton --name "Resume agent"`). It is the entry state of KS9.

## KS9: The unpacked copy when "Developer mode" goes off, and when its folder is gone

Owners: #505, #506. Run order: 5 of 5. Plan 14.6.

**Question.** What does the unpacked copy do when "Developer mode" goes off, and when its folder is gone, and does it work again after each (plan 14.6)?

**Research.** What Chrome does in both states is from general knowledge only (plan W2). The scratch setup of the gate turns on developer mode, with the comment "A restart loads an unpacked extension only in developer mode" (`test/gate/scratch/setup.go`, with no record of its own). The part "The extension is not connected: no_browser and extension_missing" of `docs/user/FAULTS.md` (#506) and step 3 of `README.md` (#505) say that "Developer mode" stays on and that the folder stays. `lba doctor` prints `<label> (<directory>), the folder of the extension is gone: <path>` for a profile whose entry names a folder with no `manifest.json` (#487, plan W2).

**Before.** The state after KS8: the copy from the zip, loaded from `~/lba-extension` and paired, "Developer mode" on, no Stop set, the program 0.5.0, and the page server.

**Steps.** Part a ("Developer mode"):

1. On `chrome://extensions`, turn "Developer mode" off through `uidrive`. Record what the LBA card shows, with `uidrive list` and an image, and the result of `inv-status.json`:
   ```sh
   EXTPAGE
   U click-on --role AXCheckBox --name "Developer mode"; sleep 3
   U list > "$LBA_GATE_OUT/KS9-a-off.ax.txt"; U shot "$O/KS9-a-off.png"
   PROBE inv-status.json KS9-a-off
   ```
2. Quit Chrome, start it, and record the same two things again: `QUIT; START; EXTPAGE; U list > "$LBA_GATE_OUT/KS9-a-restart.ax.txt"; U shot "$O/KS9-a-restart.png"; PROBE inv-status.json KS9-a-restart`.
3. Turn "Developer mode" on again, run `inv-status.json`, and record if the copy works again with no other step: `U click-on --role AXCheckBox --name "Developer mode"; sleep 10; U list > "$LBA_GATE_OUT/KS9-a-on.ax.txt"; PROBE inv-status.json KS9-a-on`. If it does not work, write what Chrome asks, do it, and record it.

Part b (the folder):

4. Quit Chrome. Run `mv ~/lba-extension ~/lba-extension.away`. Start Chrome: `QUIT; G 'mv ~/lba-extension ~/lba-extension.away'; START`.
5. Record what the Extensions page shows for LBA, what the side panel shows if it opens (the route of "The extension"), the result of `inv-status.json`, and the output of `lba doctor`. The expected code of the call is `extension_missing` or `no_browser`: record which.
   ```sh
   EXTPAGE; U list > "$LBA_GATE_OUT/KS9-b-gone.ax.txt"; U shot "$O/KS9-b-gone.png"
   PROBE inv-status.json KS9-b-gone
   G '~/.local/bin/lba doctor' > "$LBA_GATE_OUT/KS9-b-doctor.txt" 2>&1
   ```
6. Then run `mv ~/lba-extension.away ~/lba-extension`, and press the reload control of the card or load the folder again with "Load unpacked", as Chrome asks. Record which of the two was needed: `G 'mv ~/lba-extension.away ~/lba-extension'`, then the Reload of the card as in step 7 of KS8 if the card is there, else `LOAD`.
7. Run `inv-pair.json`, and record if a bind prompt came:
   ```sh
   PAIR KS9
   ```

**Expected.**
- Chrome turns off an unpacked copy when "Developer mode" is off (from general knowledge of Chrome only, not from a run).
- Chrome cannot load a copy whose folder is gone (from general knowledge of Chrome only, not from a run). The call gives `extension_missing` or `no_browser`, and `lba doctor` names the folder that is gone.
- The row has no pass rule for what Chrome shows. Its one pass rule: the copy works again at the end, so the last `inv-pair.json` passes.

**Record.** `bash test/acceptance/m5/guest/inv-g.sh record KS9 <status> "<text>"`, with the text `devmode_off=<what the card shows, image KS9-a-off.png, and the reply of browser_status>; devmode_restart=<the same after the new start of Chrome>; devmode_on=<the reply after "Developer mode" is on again, and each step that Chrome asked>; folder_gone=<what the Extensions page and the side panel show, image KS9-b-gone.png>; code=<extension_missing or no_browser, with the message>; doctor=<the lines of lba doctor>; back=<the reload or Load unpacked, as Chrome asked>; bind_prompt=<shown or not>; pair=<the reply of the last inv-pair.json>`.

**Decides.**
- `verified`. The copy works again at the end: The record is the run behind the statements that "Developer mode" stays on and that the folder stays: the part "The extension is not connected" of `docs/user/FAULTS.md` (#506) and step 3 of `README.md` (#505).
- `failed`. The copy does not work again: To the person with the facts.
- `failed`. A record that differs from one of those statements: The gate files a defect issue with the label `found-by:UC11`, and that issue corrects the statement (AM56, plan 14.6).

**After the row.** The run ends. Quit Chrome, then run `tart stop lba-inv-g`: `QUIT; tart stop lba-inv-g`. The clone keeps its state for a look until `tart delete lba-inv-g`, which comes after the records are in `test/acceptance/M5.md`.

## The record

`$LBA_GATE_OUT/records-inv-g.md` has one line for each row, with the columns `Date`, `Chrome`, `ID`, `Status`, `Record`, and `Decides`. The verb `record` of `inv-g.sh` writes it: `bash test/acceptance/m5/guest/inv-g.sh record <id> <verified|failed|blocked> "<text>" ["<decides>"]`. It adds the date and the Chrome version of the guest (from `INV_G_CHROME`, else read in the guest `lba-inv-g` or `INV_G_VM`), and it writes `~` in the place of each home folder.

- `Status` is `verified` (the expected observation holds), `failed` (it differs), or `blocked` (the row could not run to its end).
- `Record` names each observation of the row, in the keys of the part **Record.** of its section, and not only the status.
- `Decides` is the fourth argument, or else the outcome and the "goes" text of the one `decides` pair of the row with that status. When the row has two or more pairs with that status, `record` stops and lists their outcomes, and the fourth argument names the one that held. When a record differs from a statement of a user document, give the fourth argument, with the number of the defect issue that the gate filed and its label, also when the status is `verified` (KS9 has one pass rule only). The column `Defect issue` of `test/acceptance/M5.md` then takes the same number.

After the run, the gate step copies the lines of `records-inv-g.md` into the part "INV-G" of `test/acceptance/M5.md`, with the commit of the kit, the commit of the public `main`, and the number of each defect issue (AM19). The rule for a record that differs from a statement of a user document (AM56, AM71, plan 14.6): the gate files a defect issue, with the label `found-by:UC10` for KS4, `found-by:UC20` for KS6, `found-by:UC12` for KS7, `found-by:UC7` for KS8, and `found-by:UC11` for KS9, and that issue corrects the statement. No issue of the board corrects it.

## The call lists

Each is one JSON array of `test/probe` (`test/README.md`, "`test/probe`"), in the folder `guest/` of the stage.

| List | Steps | Rows |
|---|---|---|
| `inv-pair.json` | `browser_launch`, then one `tab_open` of `http://127.0.0.1:8765/m2/empty.html`. That `tab_open` is the last call, and it is the one `tab_open` on `127.0.0.1:8765` of the list. | "The first call", KS4, KS8, KS9 |
| `inv-status.json` | `tools/list`, then `browser_status` | KS6, KS8, KS9 |
| `inv-ban.json` | `tools/list`, `browser_status`, `tab_open` on the page server (saved as `tab`), and `navigate` of that tab to `http://127.0.0.1:8765/m2/empty.html?ks6=1` | KS6 |
| `inv-sandbox.json` | `browser_status`, `tab_open` on the page server, `navigate` to `http://127.0.0.1:8765/m2/buttons.html`, `read_page`, and `browser_status` again. No `browser_launch`. | KS7 |
| `inv-session.json` | `browser_status`, `tab_open` on the page server, then one pair of a `wait_file` step on `inv-tick-01` (the file `~/inv-tick-01` in the home of the guest) and a `browser_status` call | KS8 |

A call that waits for a prompt has the limit `300s`, and the `wait_file` step has `1800s`.

## Rules

- Each click and each key goes through `uidrive` with the pid of the guest Chrome.
- No policy file of Chrome, no `ExtensionInstallForcelist`, and no External Extensions file (research, STE-12 to STE-14): the extension comes only from "Load unpacked" by real clicks. No Chrome flag: Chrome starts with `open -a "Google Chrome"`, or through `browser_launch`.
- When a control has another role or name than the script says, read `uidrive list`, use what the list shows, and write the true role and name in the record.
- No step of a row runs on the host: each goes through `G`, which refuses each computer but the new guest of INV-G. On the host, the kit runs only `make gate-run-tools` (and `swiftc` for a `uidrive` of the guest), `tart`, the verbs of `inv-g.sh`, `git ls-remote` and `curl` of the README, and `jq` and `grep` on the files of the run. The kit runs no `lba` and no `install.sh` on the host, and it starts no Chrome there (plan AM2).
- A row that differs from the plan goes to the person with the facts.
