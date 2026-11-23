# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## State of the project

This repository holds LBA (Local Browser Agent) through M2.1, the hands: the Go program `lba`, the Chrome extension, the shared schema, and their tests (`cmd/`, `internal/`, `extension/`, `schema/`, `test/`). It has a build system and a test suite, and no linter. M1 (GitHub project P9) and M2.1 (GitHub project P11, PR #222 on 2026-11-21) are merged into `main`. M2.1 has the twelve tools of `toolTable` in `internal/daemon/tools.go`: the seven of M1, and `read_page`, `find`, `act`, `wait_for`, and `screenshot`. `screenshot` is in the tool list only with screenshots on, and `browser_launch` only with `launch` on, which is the default (`internal/config/config.go`). The loopback guard of M2.1 lets `act` run only when the top page and the frame of the target are on `localhost`, `127.0.0.1`, or `[::1]`. Else `act` returns `site_not_allowed` (`extension/src/guard.ts`, spec 17.3, Guard). M2.2, safety, is the next part: site permissions, protected actions, `type_secret`, `hand_over`, and the removal of the guard (spec section 13, item 2). The other tools and features in the spec belong to later milestones and do not exist yet. Do not assume them.

`BROWSER_AGENT_SPEC.md` is the source of truth (draft 0.3, 2026-10-27, with the M1 contract of 2026-11-04 in section 17.1 and the M2.1 contract of 2026-11-16 in section 17.3). Read it before you make a design or code change. `SPEC_SUMMARY.html` is a stale summary of draft 0.1; do not treat it as current. Update it when a decision changes. It records dated decisions, and it marks facts as "verified", "unverified", or "from general knowledge". Keep that distinction when you edit it.

The spec cites a `REPORT.md` (Hermes tests) that is not in this directory.

The license is Apache-2.0 (decision of 2026-11-03). `LICENSE` and `NOTICE` are in the repository root. Add a notice to `NOTICE` for each third-party dependency when you add it. Until M5, the extension is installed with "load unpacked" and the program is built from source. The `key` field in `extension/manifest.json` fixes the extension ID, so keep it.

## Commands

`docs/DEV_SETUP.md` has the setup steps.

```sh
make build   # builds ./lba and compiles the extension into extension/dist/
make test    # Go tests, Go tests with the tag lbatest, extension tests
make vet     # go vet, with and without the tag lbatest
```

`make test` starts no Chrome. The gate runs are not part of it. One tagged test runs `make gate-tools` into a temporary folder when `swiftc` is on the PATH, which can take some minutes. The gate targets:

```sh
make gate-tools               # builds uidrive and scratch in test/gate/bin; needs swiftc
make gate-preflight           # gate-tools, then the checks and a self-test on a scratch Chrome
make acceptance-chrome        # G1 of M1, on a scratch Chrome; run gate-preflight first
make investigate              # G2 of M1, on scratch Chromes
make acceptance-lifecycle     # G3 of M1: the fake side, then the live script
make investigate-m2           # the M2.1 investigation of spec 17.3, on scratch Chromes
make acceptance-m2            # G1 of M2.1: the rows of m2_chrome.sh, then CC1, CC2, CC3, CC6
make acceptance-m2-lifecycle  # G2 of M2.1, after G1: the rows of m2_lifecycle.sh, then CC4, CC5, CC7
make toolsize                 # measures the tool lists, screenshots off and on; no Chrome and no swiftc
```

`make investigate`, `make investigate-m2`, and `make acceptance-m2` run `gate-preflight` before their script. `GATE_DRY_RUN=1` with `make gate-preflight`, `make investigate`, `make acceptance-lifecycle`, `make investigate-m2`, `make acceptance-m2`, or `make acceptance-m2-lifecycle` starts no Chrome. `test/acceptance/M2.1.md` is the record form of G1 and G2 of M2.1, with the run of record of 2026-11-21. `test/README.md` and `test/gate/README.md` have the details.

## What LBA is

An MCP server that lets any MCP client (Hermes, Claude Code, others) drive the user's real, signed-in Chrome on the same computer. It is "the hands, not the brain": no model, no agent loop, no client-specific code. The first release is macOS arm64 and Google Chrome only. Local small models (Qwen-class) are a design driver: small tool schemas, text-first page reads, strict argument checks, and a loop breaker.

## Architecture (spec sections 4, 17, 18)

Five layers. Each link has its own format:

```
MCP client --(MCP JSON-RPC, stdio)--> daemon (`lba mcp`)
daemon --(JSON envelope per line, Unix socket)--> native host (`lba host`)
native host --(native messaging: 32-bit length + JSON)--> extension service worker (TypeScript, MV3)
extension --(chrome.debugger CDP, tabs, tabGroups)--> agent tab group
```

- Go, one executable `lba` with no cgo and four modes (`host`, `mcp`, `register`, `unregister`). Official `modelcontextprotocol/go-sdk` is the chosen MCP library. `mark3labs/mcp-go` is the fallback.
- One daemon per MCP client (decision 2026-10-27, as in Claude in Chrome). The client starts `lba mcp` over stdio. Each daemon owns one socket `<socket dir>/<pid>.sock` and one tab group labeled with the client name and executable path. The host watches the socket directory and connects to each socket.
- The native host is a thin relay (rule R4). Its only logic is the `client` tag and the socket duties of spec 17.1. All other state and the audit log belong to the daemon. Site permissions and protected-action prompts are enforced in the extension and shared by all clients.
- Permission prompts block the tool call until the user answers (no `permission_pending`). A repeat call joins the open prompt and does not count for the loop breaker.
- Protected actions: `chrome.downloads.onCreated` pauses a download and asks. A pattern list on the clicked element's accessible name asks before a purchase or sign-up click. Spec section 6, item 2.
- One envelope format (`v`, `id`, `type`: request/response/control/event, `tool`, `args`, `ok`, `result`/`error`) passes through every inner link. Errors carry `code`, `message`, `fix`, and `source` (`builtin`/`user`/`organization`). The error code list is in spec section 17. Go and TypeScript share one `schema/messages.schema.json`.
- Chrome native messaging limits shape the protocol: host to Chrome 1 MB per message (keep requests under 256 KB), Chrome to host 64 MiB (screenshots fit).
- Refs and clicks: `read_page` uses `Accessibility.getFullAXTree` and numbers interactive nodes `e1`, `e2`, ... A per-tab `generation` counter makes old refs return `stale_ref`. `act` click does scroll, box model, hit test (`covered` error), then real `Input.dispatchMouseEvent`. Typing into a password input uses `type_secret`.
- The relay and account link (spec section 9, milestone M6) have the lowest priority. Build nothing for them before M1 to M5 pass. Keep the daemon-to-host link behind one transport interface so a remote transport can replace it later.

## Design rules to keep when you write code

These rules come from the research and appear in spec sections 3, 5, and 6:

- R1/R2: Never route silently to a browser. With two paired browsers and no choice, return `ambiguous_browser`. Every success result starts with a header (browser identity, tab id, URL, title). A failure keeps the code form and adds `browser` when the daemon knows it (spec 17.1, Failure form; decision of 2026-11-06).
- R3: Sockets live in a per-user directory with mode 0700, not in `/tmp`. Socket files use mode 0600.
- R5: The P0 tool list must stay under 3,000 tokens. The daemon rejects malformed calls with the exact fix. After 3 identical failed calls it returns `repeated_failure` and refuses a fourth.
- R6: Every refusal names its rule source.
- R7: Report tab-group loss as a `group_lost` event on the next call.
- R8: Leave no mark in the web page. No banner, overlay, content script, or DOM change. Show agent state in the tab-group label, toolbar badge, and side panel only. The manifest has no `web_accessible_resources` or `externally_connectable`. Test T17 checks this. The side panel must be closable: the kill switch (menu item and shortcut) and permission prompts (extension window) work without it (T18). Spec 12.5 lists the traces a site can still see.
- R9: `browser_launch` runs the Chrome binary with `--profile-directory` only. Never add `--remote-debugging-*`, `--enable-automation`, `--load-extension`, `--headless`, or `--user-data-dir`. Chrome gets a fixed set of environment variables, not the environment of the client (`keptEnv` in `internal/launch/start.go`; spec 17.1, Chrome environment). Only an explicit `browser_launch` call starts Chrome (T3, T19).
- CDP domains: each tool may use only the domains in spec section 18.1. No P0 tool sends `Runtime.enable`. A tool turns off the domains that it turned on when the call ends, unless its row says otherwise. Each attach sends `Page.enable` and `Target.setAutoAttach`, and both stay on while the debugger is attached. `Emulation.setFocusEmulationEnabled` is on only inside a call (spec 18.1, rule 2, and 17.3, CDP; T20).
- The agent works only in its own tab group. Page text is untrusted data, not instructions. Credentials come from `~/.config/lba/accounts.md` (the hellollm `## site` / `- **Key:** value` format, mode 0600) through `act` `type_secret`. The model never sees the value, and the site must match (spec 6.5). Page content is marked untrusted and scanned (spec 6.12). A CAPTCHA or another step for the person goes through `hand_over` and a side-panel alert (spec 6.11). LBA has no CAPTCHA solver. Do not hide the Chrome debugger bar.

## Milestones and acceptance tests

M1 skeleton, M2 core and safety in two parts (M2.1 the hands on local test pages, then M2.2 safety; decision 2026-11-15), M3 client/model conformance, M4 P1 tools, M5 packaging for others, M6 relay. Acceptance tests T1 to T26 are in spec section 10, where T26 comes after T22. Each milestone lists the tests it must pass (section 13).

## Existing scripts (not part of LBA)

These are earlier research tools. The spec says LBA will not use them, except that the click code is a model for the `act` click.

- `prototypes/cdp.py`: Python CDP client over the Chrome debug port. It needs Chrome started with `--remote-debugging-port=9222` and the `websocket-client` package. Subcommands: `targets`, `eval <JS> [needle]`, `open <url>`, `shot <png> [needle]`, `click <JS> [needle]`.
- `prototypes/find_button.py <needle> [app_name] [max_depth]`: finds a UI element through the macOS Accessibility API (needs PyObjC and the Accessibility permission for the terminal). It exits 1 on no match.
- `research/ctx.py` and `research/ctx2.py`: print text around a string or regex in a large binary (the `claude` program). Run with `python3 -I research/ctx.py <binary> <needle>...`.
- `research/go_middleware_spike.go`: a spike (2026-11-03) of a receiving middleware on the official Go MCP SDK v1.8.0. It shows the loop breaker: the fourth identical failed `tools/call` gets `stop: repeated failure` and the handler does not run. It has the build tag `ignore`, so `go build ./...` skips it. `mcp.HasParams` is not in v1.8.0; check `r.Params == nil`. The run steps are in the file header.
- `research/scratch_chrome_spike.py` and `research/ax_press.swift`: a spike (2026-11-04) of the gate harness in spec 17.1. It runs real Chrome beside the user's Chrome with no automation flag, loads an unpacked extension with no person, and presses Cancel on the debugger bar by pid. The setup run takes the keyboard focus for about 5 seconds. The run steps are in the file header.
- `screenshots/`: four images from earlier browser tests (54 MB). Git ignores this folder. They may show signed-in pages, so check them before you share them.
