# Limits: what LBA does not protect

LBA (Local Browser Agent) lets an MCP client on this computer use your signed-in Chrome. In this page, "the agent" is that client and its model. LBA lowers the risk of an agent in your signed-in browser. It does not remove it. This page says what LBA does not protect, so that you can decide what the agent may do. [PRIVACY.md](PRIVACY.md) says what LBA stores and what leaves this computer.

## The risk that stays

In its test of August 2025, Anthropic reported an attack success rate of 23.6% without defenses and 11.2% with them, for Claude in Chrome. LBA follows the same layers: site permissions, a prompt before a protected action, the site categories, page text marked as data, and a detector of hostile page text. The layers reduce the risk and do not remove it. LBA has no measured rate of its own.

## Hostile page text

A page can hold text that tries to give the agent orders. LBA marks page text as data, and it cannot make a model obey that mark. The detector of hostile text uses fixed patterns and no model. On the fixed test set of LBA it found 37 of 55 hostile texts (0.67), and it marked 13 of 53 harmless texts (0.25):

Detector hit rate: `37 of 55`

Detector false hit rate: `13 of 53`

The detector scans the result of a call that passed, not the page of a call that failed. A node of size zero or outside the screen is not found as hidden text.

## Protected actions

LBA asks you before an action that looks like a purchase or a sign-up. The check reads the names of the controls and the address of the target, so its patterns miss some actions: a button with an icon and no name, a page in another language, and a checkout with several steps. They also hit by mistake, for example on "Sign up for the newsletter". A hostile page can rename a button so that no pattern matches. A page with a neutral name and a neutral path from its first load gives no signal at all. The financial category mode is the next layer: on a site of the financial category, LBA asks before each action (see "The site categories").

Also:

- A name that the page changed to a purchase word after the last read of the agent gets no prompt by that name.
- A move back or forward in the history to a target that you declined gets no prompt.
- The focus can move between the check of a key and the key, so the key can land in another field than the one that was checked.

## The site categories

LBA has three built-in category lists: financial services, adult content, and pirated content. On a site of a category that you did not allow in the side panel, LBA asks before each action. The lists are a first set from general knowledge, not a full list. A site that is not on a list gets no "ask before each action". You can add a site to a category with a section of your `policy.md`, for example `## Category financial`.

## Site permissions

A saved answer, "Always allow" or "Allow for this session", holds for each MCP client that works in this Chrome profile, not only for the client that asked.

A site is a registered domain, by the public suffix list that the extension holds. That list is a snapshot of one date:

Public suffix list snapshot: `2026-12-08`

A suffix that is newer than the snapshot can make two sites count as one.

The first request of a tab that an agent tab opens can load a blocked site one time through a redirect.

## Secrets

The secrets file is a plain file. A program that runs as you can read it.

A field that got a secret reads `***` in a page read. When the page shows the value as text somewhere else, LBA replaces it with `***` in later results only when the value has 6 or more characters. The memory of the typed values belongs to one client session: another client does not know a value that the first one typed, so its results do not get that value replaced.

A key with no "password" in its name, for example `PIN`, goes into each text field on its site.

## Downloads

A download that started before a restart of the extension worker can pass with no prompt. A held download stays paused after an update of the extension, and only `chrome://downloads` ends it. A download goes to the call that is open when it starts, so a download that an earlier click started can show its prompt with a later call.

## What your MCP client can do around LBA

A client with a shell tool or a file tool can reach the browser around LBA. The audit log covers LBA calls only.

The client entry sets the flags of `lba mcp`, and with `LBA_HOME` also the config folder. So `screenshots` off and `launch = false` are choices of the client entry, and not protections against a client. A tool ban of a policy file binds only the real `lba` program, because only the program enforces the ban.

A fix text of the extension can still name a banned tool, for example "Call read_page again.", because the extension does not know the ban. A text of the LBA program itself can also name a banned tool: with `screenshot` banned and screenshots on, a `read_page` of a page that draws on a canvas still gives the hint "This page draws on a canvas. Use screenshot, then act with a point." When the client follows such a text, it gets `tool_blocked`.

A ban of `clipboard` does not cover the copy, cut, and paste chords of `act` `key`, because a ban is by tool name and the chords are an action of the tool `act`. The paste chord still asks you before it reads the clipboard.

[SECURITY.md](SECURITY.md) has the threat model for a hostile client.

## The default tools and the limits of a client

Three limits come from the test runs of LBA with real clients and models.

- With the default settings the tool list has no `screenshot`, so the agent cannot read what a page draws on a canvas. The flag `--screenshots` or the config line `screenshots = true` turns the tool on. In the test runs of 2026-12-02, the canvas task failed with `screenshot` off in each of the four pairs of a client and a model.
- In the test runs with Hermes `ae2a81c` of 2026-12-02, after 3 error results in a row from one server, Hermes answered each call to that server itself for about 60 seconds. So a call does not reach LBA in that time.
- In the same runs, with the default tool mode of Hermes, a model could send the key `args` in place of `arguments`. Hermes then called the tool with no argument, or refused the call and did not name the key.

Only a change of the client removes the two limits of Hermes.

## A program on your computer

LBA cannot stop a program that runs as you. Such a program can read the secrets file, the pairing file, and the audit log, and it can start its own `lba mcp` with any client name. [SECURITY.md](SECURITY.md) has the threat model for a program that runs as you.

## What Chrome shows that LBA cannot see

Chrome shows some bubbles and dialogs of its own, outside the page, for example "Save password?" after a `type_secret` (from general knowledge of Chrome). LBA does not see them, and the agent cannot answer them. LBA never hides a dialog or a bubble of Chrome, and it never changes a Chrome setting to hide one. LBA does not see a native permission prompt of Chrome either, for example for the camera or the location. The agent can give such a tab to you with `hand_over`.

A prompt of Chrome for the camera, the location, notifications, or printing is answered by you in Chrome, and LBA gives no hand-over for it.

## The debugger bar

While LBA controls a tab, Chrome shows its debugger bar (from general knowledge of Chrome). Chrome shows one such bar at a time, and Cancel on the debugger bar can wait behind the bar "Continue where you left off" until you close that bar (from the Chromium source, and a test run of LBA on Chrome 156 on 2026-11-07). LBA cannot see the bars of Chrome, so it gives no sign for a held bar. Stop works without the bar.

## What a site can still see

LBA puts no mark in a page. A site can still see:

- a smaller viewport while the debugger bar shows (from general knowledge of Chrome),
- a navigation that looks like a cross-site load (from the Chromium source),
- input with a regular pace,
- the speed of the requests.

LBA has no CAPTCHA solver.

## The tab groups that Chrome saves

In test runs of LBA on Chrome 156 on 2026-11-07, Chrome saved each tab group of the agent as a saved tab group, with its title and its tabs, and showed a button for it on the bookmarks bar. In the same runs, a group that was open when its window closed, when Chrome quit, or when the client ended with its tabs open stayed as a saved group, and no extension API removed it. After the test runs of LBA in a real profile, on 2026-12-03 that profile still had 15 saved groups of LBA. By the Chromium source, Chrome syncs a saved tab group with your Google account when sync is on for saved tab groups, with its title and the address and the title of each tab. The part "What stays in Chrome" of [UNINSTALL.md](UNINSTALL.md#what-stays-in-chrome) says how to delete one.

## What ends when the extension updates or Chrome starts again

Chrome does not update a copy of the extension from the release zip (from the Chromium source). So an update is a step of yours: a new folder, and a press of the reload control of the extension. The part "Upgrade" of the [README](../../README.md#upgrade) has the steps. That reload ends the states below, and a Chrome restart ends the same states (from the Chrome documents of `chrome.storage`). The same states end each time that Chrome loads the extension again. Chrome can do this when you change the switch "Allow access to file URLs" of the extension (a test run of LBA of 2026-12-07 on Chrome 158; see "file_upload and the file access switch").

What ends:

- A Stop. The agent is not stopped any more, and no one clicked "Resume agent".
- Each answer "Allow for this session".
- Each "Allow once" that waits, and each kept decline.
- The mode "ask before each action" of a tab that the detector marked.
- The masks of the fields that got a secret, while a field can still hold its secret. So `screenshot` is not refused on that tab.
- The count of the password fills of a site.
- The targets that you declined.
- The prompt of a held download.
- The switch "Page scripts".
- The request list of `network_read`.
- A recording of `record_gif`, with no file.
- The download list of `downloads_list`.

Each open call ends with `no_browser`. Each agent tab stays open in its group, but it is no longer a tab of the agent: the group gets the title "disconnected · \<client>", and only `tab_add` gives such a tab back to the agent.

What stays: each "Always allow" answer, each allowed category, and the browser ID.

## file_upload and the file access switch

`file_upload` needs the Chrome setting "Allow access to file URLs" of the extension. A copy of the extension from the release zip has that access by default, and Chrome shows the switch for it on the details page of the extension, which you open from the Extensions page (from the Chromium source, and a test run of LBA of 2026-12-07 on Chrome 158). When the switch is off, `file_upload` returns `file_access_off`, and the fix of that error names the setting: `Ask the user to turn on "Allow access to file URLs" for the LBA extension on the Extensions page of Chrome.` A change of the switch can make Chrome load the extension again, which ends the states of the part above: in the test run of 2026-12-07, each change of the switch did.

## The tools for files, the clipboard, and developers

- `file_upload` refuses each path in a folder of keys, of passwords, or of LBA, with `path_blocked`. It does not see a hard link to a file inside such a folder, or a change of the file between the check of LBA and the read of Chrome.
- The paste chord of `act` `key` and the tool `clipboard` use the pasteboard of macOS, which you share with the agent. A `clipboard` write, a copy chord, or a cut chord replaces the text that you copied. After your allow, a paste chord puts the text that you copied into the page, and a `clipboard` read gives it to the agent. `clipboard` reads and writes text only.
- `network_read` writes `***` for the value of `Authorization`, `Proxy-Authorization`, `Cookie`, and `Set-Cookie`, and for no other header. So a token in another header goes to the client.
- A restart of the extension worker, also at a reload of the extension, ends the request list of each tab and each recording, with no file.
- Code that an `eval_js` script leaves in the page, such as a timer or a listener, runs on after its call. It can read the value of a later `type_secret`, and keep it or send it out.

## The audit log

The log has the calls of LBA only. It has no line for what the client did with another tool. With the cap of 50 MiB and one old file, the oldest lines go. The cap holds at the start of a client session only, so two sessions that are live for a long time can make the two files larger than 100 MiB together.

A rename at the cap replaces the old file. A client session that was live at an earlier rename still writes to that old file, so the later lines of that session are lost at the next rename.

The log is a plain file of yours, with no guard against a change.

## Not in this release

- No signed and notarized download.
- No Intel Mac, Linux, Windows, or other Chromium browser.
- No managed preference for the organization policy.
- No secure store for the secrets.
- No relay.
- The program does not update itself, and LBA never looks for a new version. The part "Upgrade" of the [README](../../README.md#upgrade) says how to learn of one.
