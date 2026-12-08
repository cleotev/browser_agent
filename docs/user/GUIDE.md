# User guide

LBA (Local Browser Agent) lets an MCP client on this computer use your Chrome. In this guide, "the agent" is that client and its model, and "a call" is one use of an LBA tool by the agent.

LBA works only in its own tab group. It asks you before it uses a site, before a purchase or a sign-up, and before a download. This guide tells what you see while the agent works, and how you use each safety feature.

## What you see while the agent works

**The tab group.** The agent works in a tab group with the title "agent · \<client>", where \<client> is the name of the MCP client. Each client has its own group. The agent does not read or change a tab outside its group.

**The badge.** The LBA icon in the toolbar has a badge. It shows one state at a time.

| Badge | Meaning |
|---|---|
| `ON` | A client has a tab in its group. |
| `?` | A prompt waits for your answer. |
| `!` | An alert waits for you: a handover, or a page that may hold instructions for the agent. |
| `STOP` | You stopped the agent. The text is white on red. |

`STOP` wins over `?`, `?` wins over `!`, and `!` wins over `ON`.

**The side panel.** Click the LBA icon to open the side panel. It shows, from the top:

- The prompts and the alerts that wait for you.
- The block "This browser", with the recorded profile of this browser.
- The block "LBA program", only when the extension cannot reach the LBA program, or when the program and the extension come from two releases that do not work together. See "The block LBA program" below.
- One block for each client, with the rows "Client", "Path", "Browser", and "Tabs". "Path" is the path of the client program. With no client and no block "LBA program", the panel shows "No client is connected."
- The blocks "Sites", "Categories", and "Page scripts".
- The list of the calls. Each line has the time, the client, the tool, the site, and the status.
- The stop area, with the button "Stop agent". It stays in view when the rest of the panel scrolls.

You can close the side panel. A prompt then opens in a small extension window, and the badge shows `?`. The menu item and the shortcut of Stop also work with the panel closed.

**The block LBA program.** The extension talks to the LBA program on this computer. When that fails, the block "LBA program" says why and what you do. It shows one of these states:

| The block says | What you do |
|---|---|
| "Chrome cannot find the LBA program." | Install LBA. If LBA is installed, run `lba register` in Terminal. |
| "The LBA program does not accept this extension." | The registration is from another version of LBA. Run `lba register` in Terminal. |
| "The LBA program stopped." | Run `lba doctor` in Terminal. It finds the fault and gives the fix. |
| "The LBA program is older than this extension." | Run the LBA install command again. Then start your MCP client again. |
| "This extension is older than the LBA program." | Get the extension of the new LBA release and put it in place of the extension folder. Then press the reload control of LBA on the page `chrome://extensions`. The reload ends a Stop and each answer "for this session". |

In the first three states, the block also shows the text of Chrome after "Chrome says:", and the line "LBA tries again every 30 seconds." Click "Try again" to try at once: while the try runs, the button reads "Trying…" and is off, and the line of the 30 seconds is gone. The block goes away when a client connects. In the last two states, the rows "Extension" and "Program" show the release version of each, and each call of that client returns `protocol_mismatch`. A try cannot end such a state, so it has no button "Try again". Each state has the link "Open the fault guide", which opens the part of [FAULTS.md](FAULTS.md) for that state in a new tab.

**The debugger bar.** While the agent works, Chrome shows its debugger bar below the toolbar. The bar says that Local Browser Agent started debugging this browser, and it has a button Cancel. LBA does not hide this bar.

**The page.** LBA puts no mark in a web page: no banner, no overlay, and no change of the page. The agent state shows only in the tab group, in the badge, and in the side panel.

## Site permissions

The agent reads or changes a page only on a site that you allow. A call asks for its site when the site has no saved answer.

- `navigate` and `tab_open` with a `url` ask for the site of the target address. `navigate` with `back` or `forward` asks for the site of the history entry.
- `act`, `read_page`, `page_text`, `find`, `screenshot`, `form_fill`, `file_upload`, `clipboard`, `console_read`, `network_read`, `eval_js`, `wait_for` with `until` set to `text`, `ref`, or `idle`, and `record_gif` with `op: start` ask for the top site of the tab.
- These ask for no site: `browser_status`, `browser_launch`, `tab_list`, `tab_close`, `tab_open` with no `url`, `hand_over`, `tab_add`, `downloads_list`, `wait_for` with `until: user_done`, and `record_gif` with `op: stop`.

The prompt shows in the side panel, or in the extension window when the panel is closed. The call waits until you answer. The wait has no time limit. The prompt has these lines:

1. "Allow \<client> to use \<site>?" For a target in a frame of another site, the line is "Allow \<client> to use \<frame site> in a frame of \<top site>?"
2. The path of the client program.
3. "The agent can read this site and act on it in its own tabs. It asks again before a purchase, a sign-up, or a download."
4. "A saved answer holds for every client on this computer."

A button takes no press for 500 ms after the prompt shows, so a quick second click cannot answer the next prompt by mistake.

| Choice | What it does |
|---|---|
| "Allow once" | Allows this call only. |
| "Allow for this session" | Allows the site until Chrome quits, until the last window of the profile closes, or until the extension reloads or updates. |
| "Always allow" | Allows the site. The answer is kept in the Chrome profile. |
| "Decline" | The call returns `site_not_allowed`. For 120 seconds, the same call gets the same refusal with no prompt. A decline is not saved as an answer for the site. |

To close the prompt window counts as "Decline". All clients share the saved answers.

**What a site is.** A site is the registered domain, so `a.github.io` and `b.github.io` are two sites, and `www.example.com` and `mail.example.com` are one site. For an IP address, for a name with one label such as `localhost`, and for a name under `.localhost`, the site is the host and the port. So `localhost:8765` and `localhost:8080` are two sites. The scheme does not count: `http` and `https` are one site.

**Frames.** A page can show a frame of another site. An action on a target in such a frame asks one more time, for the site of the frame. A read asks for the top site only.

### Saved sites and categories

The side panel has two blocks for your answers.

**"Sites"** lists each saved answer as "\<site> · always" or "\<site> · this session". Each line has the button "Remove". After a remove, the next call on that site asks again. With no saved answer, the block shows "No saved site."

**"Categories"** has three lines: "Financial services", "Adult content", and "Pirated content". Each line shows one of these states:

| State | Button | Meaning |
|---|---|---|
| "asks before each action" | "Allow" | The start state. On a site of the category, the agent asks you before each action. |
| "allowed" | "Ask again" | You allowed the category. Its sites act as other sites do. "Ask again" goes back to the start state. |
| "blocked by you" | none | Your policy file blocks the category. |
| "blocked by your organization" | none | The policy file of your organization blocks the category. |

A site in a category that is not allowed still needs your answer to the site prompt. After that, each action of the agent on it asks you, with the prompt of "Other prompts" below. Only the side panel can allow a category: no file can turn this prompt off. A block of a category in a policy file wins over "Allow". Each site of a blocked category then returns `site_blocked`.

## Other prompts

Each of these prompts shows in the side panel, or in the extension window when the panel is closed. Each waits for you with no time limit. For 120 seconds after a decline of any of them but the download prompt, the same call gets the same refusal with no new prompt.

**A protected action.** The agent asks before some actions, also on a site that you allowed. The prompt says what the client wants to do, for example "\<client> wants to click "\<name>" on \<site>." It shows the path of the client program, one line for each reason, and the source of the rule: "Source: built-in rule", "Source: your rule", or "Source: rule of your organization". The buttons are "Allow" and "Decline". These start the prompt:

- A control whose name is a purchase or sign-up word. A control that had such a name before the page changed it also counts.
- A form that asks for a new password or for card data.
- A page or a target whose address is a sign-up or checkout address.
- A target that you declined before. The prompt then says "You declined this before."
- A press of Enter or Space with no target, when LBA cannot see which control gets the key.
- Each action on a tab that asks before each action: a tab on a site of a category that is not allowed, and a tab with the alert of "Hand over" below for a page that may hold instructions.
- A name, an `autocomplete` value, or a path segment of a policy file (see "The policy file").

"Allow" runs this one action. "Decline" returns `protected_action_declined` to the agent, and the action does not run.

**A download.** A download that a tab of the agent starts stays paused, and LBA asks you. The prompt says "A tab of \<client> started a download from \<host>.", shows the file name, and says "The download is paused. A decline removes it." The buttons are "Allow download" and "Decline".

**The tab picker.** The agent can ask for one of your own tabs with `tab_add`. The prompt says "\<client> asks for one of your tabs." and lists the tabs under "Your tabs". Select one and click "Add tab". The agent sees only the tab that you pick, and the tab joins the group of the agent. With no tab that the agent can use, the prompt says "You have no tab that the agent can use." and has only "Decline". A decline returns `declined` to the agent.

**The upload of a file.** `file_upload` asks before each file, also on a site that you allowed. The prompt has these lines:

1. "\<client> wants to upload \<file name> to \<site>."
2. The path of the client program.
3. The file line: the path of the file, with `~` for your home folder, and the size, in the form `<path> · <size>`. The size reads as `42 bytes`, `3.1 KB`, or `12.4 MB`, where 1 KB is 1,000 bytes.
4. "The file leaves this computer."
5. "Source: built-in rule"

"Allow" sends this one file one time. Two files are two prompts. "Decline" returns `protected_action_declined`, and no file goes to the page. LBA never uploads a file from a folder of keys or passwords, or its own files: such a call returns `path_blocked` with no prompt.

**The read of the clipboard.** `clipboard` with `op: read` asks each time. The prompt says "\<client> wants to read the clipboard on \<site>." and gives the reason "The clipboard can hold data from outside the browser." The prompt does not show what the clipboard holds. "Allow" reads the clipboard one time. "Decline" returns `protected_action_declined`. `clipboard` with `op: write` has no prompt of its own.

**The paste chord.** The agent can press the paste chord with `act` `key`: the key V with Meta. The paste puts the clipboard into the page, so it asks with the same reason. The prompt says "\<client> wants to press Meta+V on \<site>." When the target has a name, the text also has that name in quotation marks before the site. "Allow" runs the paste one time. With "Decline", no key goes to the page.

## The policy file

A policy file adds rules to the built-in rules of LBA. It can block a site, a category, or a tool. It can add sites to a category. It can add names, `autocomplete` values, and path segments that ask before an action. It only adds rules: it cannot turn off a site prompt or a protected-action prompt.

- Your file is `~/.config/lba/policy.md`. With the environment variable `LBA_HOME` set, it is `$LBA_HOME/policy.md`.
- The file of an organization is `/Library/Application Support/lba/policy.md`.
- A missing file is normal.
- LBA reads both files only when a client session starts. An edit counts from the next client session.

The file is Markdown.

- A line `## <name>` starts a section. The case of the name and its runs of spaces do not count, so `## BLOCK` is `## Block`.
- A line that starts with `- ` (a dash and a space, at the start of the line) is an item. The spaces at the two ends of the item do not count.
- Each other line is ignored, also an indented item such as `  - x`, and `-x`, `* x`, `# Block`, and `### Ask names`.

| Section | Items |
|---|---|
| `## Block` | A host, which also covers its subdomains, with an optional port and an optional path prefix. The agent cannot open the site: a call returns `site_blocked`. |
| `## Ask names` | A control name that asks before an action, as the built-in purchase and sign-up words do. |
| `## Ask autocomplete` | An `autocomplete` value of a form field that asks before an action. |
| `## Ask paths` | One path segment of an address, with no `/`, that asks before an action. |
| `## Block categories` | `financial`, `adult`, or `piracy`. |
| `## Category financial`, `## Category adult`, `## Category piracy` | A site to add to that category: a host with an optional port. |
| `## Block tools` | A tool name. See "Block a tool" below. |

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

## Block tools
- eval_js
```

**Item forms that LBA takes.**

- A `Block` item: `example.com`, `localhost:8080`, `example.com/admin`. A `Category` item: `mybank.example`, `localhost:8080`.
- In these two sections, LBA cuts `http://` or `https://` from the start, and one `/` at the end of an item with no other path. It makes the host lower case. So `https://Bank.Example/` is taken as `bank.example`. A path keeps its case.
- A host is a name, an IPv4 address, or an IPv6 address in brackets, such as `[::1]:8080`. A port is 1 to 65535.
- `Ask autocomplete`, `Ask paths`, `Block categories`, and `Block tools` items are made lower case. An `Ask names` item is any text, kept as you wrote it.

**Item forms that LBA leaves out.**

- A wildcard, such as `*.example.com`. Write `example.com`, which also covers the subdomains.
- A host that is not ASCII, such as `bücher.example`. Write its `xn--` form, `xn--bcher-kva.example`.
- A host with a space or another character that a host name cannot have, a scheme other than `http://` or `https://`, and an item with no host, such as `/admin`.
- A `Block` path with a space, `*`, `?`, `#`, or a character that is not ASCII. Write percent escapes in a path.
- A `Category` item with a path.
- An `Ask autocomplete` item with a character other than a letter, a digit, or `-`. An `Ask paths` item with a `/`. A `Block categories` item other than the three names.
- An empty item, and an item with a tab or another control character.
- Each item under a section with an unknown name, such as `## Blocked`, and each item before the first section.

A left-out item gives no error. The other items of the file still count, and only the count `user_policy_skipped` or `organization_policy_skipped` of `browser_status` shows the item. `lba mcp` also writes one line to its standard error with the line numbers, never the text, for example `lba mcp: user policy: left out 4 items, at lines 3, 4, 14, 16`.

**The file checks.**

- Your file: you own it, and neither the file nor its folder lets a group or others write. So the file modes 0600 and 0644 pass, and 0664 fails.
- The file of an organization: root owns the file and its folder, neither lets a group or others write, and the file is no symbolic link.
- The limits: 2,000 items, 100 bytes for each item, and 1 MiB for the file. Over any limit, the whole file gives no rule.

**The status.** `browser_status` shows one status for each file, in `user_policy` and `organization_policy`:

| Status | Meaning |
|---|---|
| `none` | No file. |
| `ok` | LBA took the file. Only this status gives rules. |
| `unsafe` | A file check failed, or LBA could not read the file. |
| `too_large` | The file is over a limit. |

`browser_status` also shows `user_policy_rules` and `organization_policy_rules`, the count of the items that LBA took, and `user_policy_skipped` and `organization_policy_skipped`, the count of the items that it left out. The side panel shows no policy state.

**Check a rule after an edit.**

1. Start a new client session.
2. Let the agent call `browser_status`. `user_policy` must be `ok`, and `user_policy_skipped` must be 0. Else compare your items with the forms above.
3. Let the agent open a tab and `navigate` to one blocked site. The call returns `site_blocked` with the source `user`, and no site prompt shows.

### Block a tool

An item of `## Block tools` is a tool name, in any case, such as `eval_js` or `file_upload`.

- The tool leaves the tool list of the client. A call of it returns `tool_blocked`, with the source `user` for your file and `organization` for the file of an organization. With a ban in both files, the source is `organization`.
- `browser_status` cannot be banned. An unknown name counts as a left-out item, and so does `browser_status`.
- You can also ban a tool that a setting turns off.
- `browser_status` shows `user_policy_tools` and `organization_policy_tools`: the count of the distinct tool names that each file bans. A tool item is in no other count, so it is not in `user_policy_rules`. A name that comes two times counts one time.
- The ban counts from the next client session.
- An older `lba` does not know the section. It leaves the items out with no error, and bans nothing.

Two limits:

1. A fix text of the extension can still name a banned tool, because the extension does not know the ban. For example, with `read_page` banned, a refusal can still have the fix "Call read_page again." The client then gets `tool_blocked` when it follows that fix. A text of the LBA program itself can also name a banned tool: with `screenshot` banned and screenshots on, a `read_page` of a page that draws on a canvas still gives the hint "This page draws on a canvas. Use screenshot, then act with a point."
2. A ban of `clipboard` does not cover the copy, cut, and paste chords of `act` `key` (the key C, X, or V with Meta), because a ban is by tool name and the chords are an action of the tool `act`. The paste chord still asks you before it reads the clipboard (see "Other prompts").

[LIMITS.md](LIMITS.md) has the other limits of LBA.

## The secrets file

The agent can type a user name or a password that it never sees. It calls `act` with `action: type_secret`, the field of the page, and the name of a key, for example `Password`. LBA reads the value from your secrets file and types it into the field. The model never sees the value: the result of the call does not hold it.

- The file is `~/.config/lba/accounts.md`, or `$LBA_HOME/accounts.md` with `LBA_HOME` set.
- The config key `secrets_file` names another file: an absolute path, or one that starts with `~/`.
- LBA reads the file at each `type_secret` call, so an edit counts at once.

A sample:

```markdown
# LBA accounts

## example.com
- **Username:** ada
- **Password:** (the secret)
```

**How LBA reads the file.**

- A line `## <heading>` starts a section, and a line `- **<Key>:** <value>` in a section is an entry. Each other line is ignored, also an indented one.
- Key names compare with no case, so the key name `password` finds `Password`. The first entry of a key in a section wins. An empty value counts as no value.
- The heading is a host. LBA makes it lower case, and it cuts `http://` or `https://` and everything from the first `/`. A port stays. So a local page on `http://localhost:8765` needs the heading `## localhost:8765`.
- A heading matches a site when it equals the site, or when it ends with a dot and the site. So `www.example.com` and `example.com` match the site `example.com`, and `notexample.com` does not.

**The modes.** You must own the file and its folder, and neither may have a group or other bit. Use the mode 0700 for the folder and 0600 for the file:

```sh
chmod 700 ~/.config/lba
chmod 600 ~/.config/lba/accounts.md
```

Else the call returns `secrets_unsafe`, and LBA reads nothing. A missing file returns `secret_not_found`.

**The limits of use.**

- LBA types a value only on the site of its section: the top page and the frame of the field must both be on that site. Else the call returns `secret_site_mismatch`. The same code comes when the file has no section for the site and another section has the key. Then check the address of the page before you add a section.
- Each site gets at most two password fills in one browser session. The third returns `secret_attempts`. Then sign in yourself.
- After a fill, a read of the page shows `***` in place of the value. While the secret is on the page, `screenshot` returns `secret_visible`.

**Two rules for the file.**

1. A section heading is a host in ASCII. For a host that is not ASCII, write the `xn--` form, such as `## xn--bcher-kva.example` for `bücher.example`. A heading with another character matches no site.
2. A key whose name has "password", in any case, goes only into a password field, or into a field that an earlier `type_secret` filled and LBA still hides. Else the call returns `bad_args` with the message "A password key goes only into a password field.", and nothing is typed.

## Hand over

Some steps need you, such as a CAPTCHA. LBA has no CAPTCHA solver. For such a step, the tab goes to you.

**The start.** A handover starts when LBA finds a CAPTCHA on a page of the agent, or when the agent calls `hand_over` with a reason. The tab is then yours. The calls that change the tab, such as `act`, `navigate`, and `tab_close`, return `user_has_control`. The read tools still work.

**The alert.** The tab comes to the front, the badge shows `!`, and the side panel shows an alert with the button "Done":

- For a CAPTCHA: "A CAPTCHA appeared on \<host>. Solve it in the tab, then click Done."
- For a `hand_over` of the agent: "\<client> asks you to do a step on \<host>.", then "Reason: \<reason>", then "Do the step in the tab, then click Done."

**With the side panel closed.** The alert shows in the extension window. The window adds the line "You can close this window. The alert stays in the side panel until you click \<button>.", with Done or Clear for \<button>. The extension also makes a system notification with the title "LBA needs you". To close the window is not "Done": the alert stays, and the side panel shows it.

**The end.** Do the step in the tab, then click "Done". The tab is the agent's again. A CAPTCHA handover also ends with no click when the agent waits for you and two reads of the page, 1 second apart, find no CAPTCHA. Stop ends a handover too, and its tab stays open.

**A page that may hold instructions.** Page text is data for the agent, not a command. When LBA finds text on a page that looks like instructions for the agent, it shows another alert: "A page on \<host> may hold instructions for the agent.", then the text that matched, then "The agent now asks before each action on this tab. Click Clear to end that." The alert has the button "Clear". Until you click "Clear" or close the tab, each action of the agent on this tab asks you first.

## Stop and Resume

Stop ends all agent calls in this browser at once, for every client. Stop also does this:

- It closes each open prompt. The call that waited returns `stopped`.
- It cancels each paused download. A download that a tab of the agent starts while the agent is stopped is cancelled with no prompt.
- It ends each handover. The tab stays open.
- It turns "Page scripts" off, and it discards each recording of `record_gif` with no file.

Three controls stop the agent. The second and the third work with the side panel closed.

1. The button "Stop agent" in the side panel.
2. The item "Stop agent" in the menu of the LBA toolbar icon.
3. The keyboard shortcut. The extension suggests the key Control+Shift+S on macOS.

While the agent is stopped:

- The badge shows `STOP` on red.
- Each call returns `stopped`. Only `browser_status` and `tab_list` still answer, and `browser_status` has `stopped: true`. A `browser_launch` for a browser that is connected and bound already returns that status too.
- The side panel shows "The agent is stopped." and the button "Resume agent". The menu item reads "Resume agent".

To resume, click "Resume agent" in the side panel or in the menu of the toolbar icon. The shortcut only stops. Resume does not turn "Page scripts" on again.

**The shortcut.** The stop area of the side panel shows the key, as "Shortcut: \<key>". When the shortcut has no key, the panel shows "Shortcut: none" and the text "The stop shortcut has no key. Set one in chrome://extensions/shortcuts." On that page, the extension has the name Local Browser Agent, and the command has the name "Stop agent". The panel reads the key again each time that it opens.

## Page scripts

The tool `eval_js` runs a script in a page of the agent and returns its value. A script can read and change the page, so the tool is off until you say two things:

1. The line `eval_js = true` in the config file `~/.config/lba/config` puts the tool in the tool list. This key has no flag, so an MCP client entry cannot turn it on. It counts from the next client session.
2. The switch "Page scripts" of the side panel must be on.

The block "Page scripts" of the side panel shows the line "Page scripts · off" with the button "Turn on", or the line "Page scripts · on" with the button "Turn off". Its help text is "When this is on, a client with eval_js can run scripts in the pages of its tabs. It turns off at Stop and when Chrome quits."

- While the switch is off, each `eval_js` call returns `script_off` with the source `user`, and no prompt opens.
- The switch is one value for this browser. It holds for each client that has the key on.
- The switch turns off when you click "Turn off", at Stop, when Chrome quits, and when the extension reloads. Resume does not turn it on again.
- `eval_js` asks for the site as each other page tool does.
- After a secret went into a page through `type_secret`, `eval_js` returns `secret_visible` there until the page changes.

A ban in a policy file also keeps the tool out of the tool list (see "Block a tool").

## The profile of this browser

Chrome can have more than one profile. When you use LBA in two profiles, record which profile each browser is, and give each a label:

1. Click the LBA icon in the toolbar to open the side panel.
2. In the block "This browser", click "Pick a profile". If a profile is already recorded, click "Change".
3. Select the profile of this browser, and type a label of 1 to 40 characters.
4. Click "Save".

The form says "This records a name. It does not start or stop the agent." The label is a name for you and for the agent. It gives no access and takes none. `browser_status` then shows it in `label`, and the block of each client shows it in the row "Browser". When two browsers are connected and the agent did not choose one, a call returns `ambiguous_browser`, and its message names each recorded browser by its label and its profile folder.

A pick needs a running MCP client. With no client, the button is off, and the block shows "Start an MCP client, then pick again."

The client reads the list of the profiles from the files of Chrome. When you click "Pick a profile" or "Change" and no client has a list, the form does not open, and the block shows "LBA could not read the profile list." with the button "Cancel". When macOS does not let LBA read the list, the block shows instead:

1. "macOS does not let LBA read the profile list of Chrome."
2. "Give Full Disk Access to the app that starts your MCP client, for example Terminal:"
3. "System Settings > Privacy & Security > Full Disk Access"
4. "Then quit that app, open it again, start the MCP client again, and pick again."

It has the button "Cancel" and the link "Open the fault guide". In that case, while no profile is recorded, a `browser_launch` with no profile returns `launch_failed` with the message "macOS refused the read of the Chrome profile data". `lba doctor` shows a fault in its check `profiles` when the app that runs it has no Full Disk Access either.

## More

- [REFERENCE.md](REFERENCE.md): each command, each tool with its fields, each config key, and each error code with its message and its fix.
- [FAULTS.md](FAULTS.md): what you do when something fails.
- [LIMITS.md](LIMITS.md): what LBA does not do, and the known limits.
- [PRIVACY.md](PRIVACY.md): what LBA keeps on this computer, and where.
- [SECURITY.md](SECURITY.md): what LBA protects against a hostile page, program, or MCP client, and what stays a limit.
