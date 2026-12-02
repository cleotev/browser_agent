# M3 spikes

The record of the two client spikes of M3 (plan A1 and A2, `docs/M3_PROJECT_PLAN.md`): the facts of Hermes (#348, H1 to H16, the section `## Hermes`) and of Claude Code (#349, K1 to K16, the section `## Claude Code`) that the runner (#352), the tool list measure (#353), and the chain issues (#354 to #356, #360, #361) use. In Phase V (ruling R28, #384) each section was written in the tart VM from a read of the source or from a VM step with no model. Step R1 of #384 ran each live part on the remote Mac on 2026-12-01, and each block now has its live result. Each fact has one block: the fact, the result, the kind, the date with the versions, the command, and the output lines that prove the result. A credential is written as its variable name, never as a value. No command in this file stops a program by name (`test/gate/static_test.go` scans it): a process is stopped only by its pid.

Ruling of the person, 2026-12-01: the local model on oMLX is `Inkling-2-Mini-oQ4e-mtp`, in place of `Qwen3.8-27B-MLX-4bit`. Each run of step R1 that calls the local model ran with `Inkling-2-Mini-oQ4e-mtp`, and its block names the model. The text of a code read of 2026-11-26 that names the Qwen model stays as it was read. The cell ids `hermes-qwen` and `claude-qwen` and the files of step R2 (`test/acceptance/m3/cells.json` and the others) are not changed by this record.

Step R1 changes no file but this one. A live fact that differs from a value of Phase V in `cells.json`, in a client template, in `test/acceptance/M3.md`, in the runner, or in the spec is written in its block and in the table "Facts of step R1 for step R2" at the end of each section. Step R2 of #384 makes the changes, after the answer of the person.

The files of each run of step R1 (streams, tee logs, audit files, request dumps, and the cut of the oMLX log) are in `~/lba-gate-evidence/m3/r1-20261201T162644Z/spike/` on the remote Mac, under the names that the commands below give them. It is a copy of the run files, the scripts, and the helper file of `$SPIKE`, with `config.yaml` and `logs/agent.log` of each Hermes home, and the two cache files of the hosted homes. The output of a command that was typed by hand (a `ps` line, an exit code, a version) is in this record only. Two files beside the copy help a second reader: `r1-notes.txt` has the command line of each run that no script file holds, and `r1-second-read.txt` has a second read of the versions, the model list, and the checkout, at 17:26Z. No file there holds the hosted key (`grep -rlF` with the value of the variable printed no file name).

## Hermes

### Phase V (the tart VM, ruling R28) and step R1 (the remote Mac)

By the ruling of the person of 2026-11-26 (R28, #384), this section was first written in the tart VM, where no client, no oMLX, and no model can run. A fact has the kind "live" when a run on the remote Mac (plan D13) measured it, and "code read" when a read of the source settled it. In Phase V, each block but H10 had a mark that its value was not yet measured, and each part that needed a live run named the command of step R1. Step R1 ran these commands on 2026-12-01, from 16:34Z to 16:52Z (and one more run, `h8-wait`, from 17:01Z to 17:03Z), and no block has that mark now. A block of the kind "live" keeps the lines of the code read of 2026-11-26 where they explain the live result; such a line starts with a file name and a line number. Step R2 fixes each value that R1 changes.

Three results of step R1 are not what Phase V expected, and each needs an answer of the person before step R2 (the table at the end of this section has the list):

- H8 and H9: Hermes `ae2a81c` has a circuit breaker for each MCP server. After 3 calls in a row that end with an error result, it stops each call to that server for 60 s. So the fourth identical call does not reach LBA, and no shape gave a `repeated_failure` line through Hermes.
- H11: with `--format stream-json`, Hermes refuses `--run-budget` and exits 2 before the turn. The template `test/acceptance/m3/clients/hermes/client.json` has both.
- H12 and H13: OpenRouter refused each request for `anthropic/claude-sonnet-5.5` with HTTP 402, because the account of the key has no credits. So no hosted answer came through Hermes, and the hosted parts of H12 and H13 are not measured.

Step R1, part 2 (2026-12-01, 22:03Z to 22:07Z, after the person added credits and answered A2, #384): the hosted run of H12 gave the audit line pair of `browser_status`, and the hosted part of H13 is measured: Hermes writes no line with the served model, so the result is "no source" (the blocks H12 and H13). The decision of the orchestrator on H8 and H9 is in the block H8.

The sources of this section, read on 2026-11-26 in the tart VM:

- Hermes, revision `ae2a81c` (`ae2a81ccc00e9b7c06301523e5bb09608397149c`, 2026-11-16). The checkout is `/Users/cleo/hermes/src/hermes-agent` on the remote Mac (`/Volumes/My Shared Files/cleo/hermes/src/hermes-agent` in the VM). Its `HEAD` is `8fc0374447`, 2,818 commits after `ae2a81c`, and several files differ, so each read goes through `git show ae2a81c:<file>`. The checkout is a partial clone (`origin ... [blob:none]`), so each read has `--no-lazy-fetch`: a lazy fetch would write into the checkout of the person. All blobs of `ae2a81c` are present (a `git archive` of it exits 0 with no fetch).
- oMLX 0.8.3, the installed package `/Users/cleo/.local/share/omlx/venv/lib/python3.12/site-packages/omlx` (`omlx-0.8.3.dist-info`), and `~/.omlx/settings.json`, `~/.omlx/model_settings.json`, and `~/.omlx/logs/` of the remote Mac, read only. The keys of the `auth` block of `settings.json` are not copied here.
- `lba` at `534d565` (the base of this branch), built with the tag `lbatest` (`make gate-lba`).

The sources of step R1, 2026-12-01, on the remote Mac (macOS 27.0.1, Apple M5 Pro, 64 GB):

- Hermes `ae2a81c`, built in `$SPIKE` from a `git archive` (H1): Python 3.14.7, `mcp` 2.3.0, `jsonschema` 4.26.0, `openai` 2.54.0. `$SPIKE/hermes-ae2a81c` holds the files of the archive, so a line `<file>:<line>:` of step R1 was read there.
- oMLX 0.8.3 with the model `Inkling-2-Mini-oQ4e-mtp` (`/v1/models`: `model_type` `vlm`, `max_model_len` 1048576; `/v1/models/status`: `max_context_window` 1048576, `max_tokens` 32768, `estimated_size` 17689868022, `config_model_type` `inkling2_loop`). The time stamps of `~/.omlx/logs/server.log` are local time, 8 hours behind UTC.
- `lba` at `8e52a83` (the tip of `project/13`), built with the tag `lbatest` (`make gate-lba`) in the worktree of the issue. `make m3-base` gave 15 `BASE ... PASS` lines, 19 `ANCHOR` lines, and no `FAIL`, and `make gate-preflight` passed each check (the two files `r0-m3-base.txt` and `r0-gate-preflight.txt` of the evidence folder).

The code-read commands use these names. `hs` prints `<line>: <text>`, and each output line below puts the file in front, as `<file>:<line>:` at `ae2a81c` (Hermes) or in oMLX 0.8.3.

```sh
HERMES_SRC=/Users/cleo/hermes/src/hermes-agent
OMLX_SRC=/Users/cleo/.local/share/omlx/venv/lib/python3.12/site-packages/omlx
hs() { git --no-lazy-fetch -C "$HERMES_SRC" show "ae2a81c:$1" | awk -v r="$2" 'BEGIN{split(r,a,",")} NR>=a[1] && NR<=a[2] {print NR": "$0}'; }
# usage: hs tools/mcp_tool_schema.py 176,187
```

### Setup for step R1

Each command of a live part below ran on the remote Mac, one live run at a time (plan rule R7), in a shell with these names. In step R1 of 2026-12-01, `REPO` was the worktree of the issue, `/Users/cleo/browser_agent/.claude/worktrees/issue-384` at `8e52a83`, so the `LBA_BIN` of each config and the `ps` lines of each run named that path. The output lines below write it as `<worktree>`.

```sh
SPIKE=/Users/cleo/lba-m3-spike          # keep it short: see the socket path note below
HERMES_SRC=/Users/cleo/hermes/src/hermes-agent
REPO=/Users/cleo/browser_agent           # the checkout of this repository
H="$SPIKE/venv/bin/hermes"
mkdir -p "$SPIKE/root" && chmod 700 "$SPIKE/root"
make -C "$REPO" gate-lba                  # test/gate/bin/lba, tag lbatest
make -C "$REPO" gate-tools                # test/gate/bin/auditcount (#351), among others
go -C "$REPO" build -o "$SPIKE/fakeserver" ./test/fakeserver   # for H14 only; -C: go build needs the module as its folder
```

The socket path. The tagged `lba` makes its socket at `$LBA_TEST_ROOT/state/sock/<pid>.sock`, and the limit of a socket path is 103 bytes. In the VM step, a root under the long scratch folder of the session failed at once with `lba mcp: paths: socket path over limit: .../root/state/sock/45188.sock is 155 bytes, the limit is 103`. `/Users/cleo/lba-m3-spike/root/state/sock/<pid>.sock` is about 50 bytes.

The tee script `$SPIKE/tee-lba.sh` (mode 755), as the issue gives it. It is a spike tool and does not go into the repository. Hermes passes `PATH`, `HOME`, `USER`, `LANG`, `LC_ALL`, `TERM`, `SHELL`, `TMPDIR`, and `XDG_*` of its own environment to a stdio server, plus the `env` block of the entry (`tools/mcp_tool_config.py:147`, `:199-208`), so `tee` is found on `PATH`.

```sh
#!/bin/sh
# usage in config.yaml: command: $SPIKE/tee-lba.sh
tee -a "$SPIKE_IN_LOG" | "$LBA_BIN" mcp "$@" | tee -a "$SPIKE_OUT_LOG"
```

H14 needs a second script, `$SPIKE/tee-fake.sh`, because `test/fakeserver` refuses any argument (`test/fakeserver/main.go:53-56`), and so it cannot take the `mcp` of the first script:

```sh
#!/bin/sh
tee -a "$SPIKE_IN_LOG" | "$FAKE_BIN" "$@" | tee -a "$SPIKE_OUT_LOG"
```

The Hermes homes. `$SPIKE/home-deferred/config.yaml` has no `tools.tool_search` key, so the default `enabled: "auto"` applies (H6). In step R1 the model line names the model of the ruling of 2026-12-01:

```yaml
model:
  default: "Inkling-2-Mini-oQ4e-mtp"
  provider: "custom"
  base_url: "http://127.0.0.1:8000/v1"
mcp_servers:
  lba:
    command: /Users/cleo/lba-m3-spike/tee-lba.sh
    args: []
    env:
      LBA_BIN: /Users/cleo/browser_agent/test/gate/bin/lba
      LBA_TEST_ROOT: /Users/cleo/lba-m3-spike/root
      LBA_TEST_CHROME_HOME: ""
      SPIKE_IN_LOG: /Users/cleo/lba-m3-spike/in.jsonl
      SPIKE_OUT_LOG: /Users/cleo/lba-m3-spike/out.jsonl
```

`$SPIKE/home-eager/config.yaml` is the same text with these lines added at the end:

```yaml
tools:
  tool_search:
    enabled: "off"
```

The issue cites `/Users/cleo/hermes/home-eager/config.yaml:89-91` for this form. On 2026-11-26 the shared folder has no `hermes/home-eager` (only `hermes/home-prompted`), so the form here comes from the default of the key (`hermes_cli/config_defaults.py:1943-1944`, H6).

Step R1 made five more homes from these texts: `home-new` (a copy of `home-deferred/config.yaml`, H7), `home-hosted` (only the `mcp_servers` block, H12), `home-hosted-eager` (the `mcp_servers` block and the `tools.tool_search` lines, H16), `home-eager-fake` (the eager text with the second server `fake`, H14), and `home-eager-fake-budget` (that text with the key `agent.run_budget_seconds`, H11).

Before each run with the local model, `curl -s http://127.0.0.1:8000/v1/models | jq -r '.data[].id'` lists `Inkling-2-Mini-oQ4e-mtp`.

The environment of a run. The shell of step R1 was a Claude Code session, and it also held the hosted key. So each client of step R1 started through `clean`, which passes a fixed set of variables and no other one. `KEEP` names a variable that passes too. A value is never written on a command line:

```sh
clean() { (   # usage: clean <command...>, or KEEP=OPENROUTER_API_KEY clean <command...>
  for v in $(env | cut -d= -f1); do
    case " HOME USER LOGNAME SHELL LANG TMPDIR $KEEP " in *" $v "*) ;; *) unset "$v" 2>/dev/null ;; esac
  done
  export PATH="$HOME/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin" LANG=en_US.UTF-8 DISABLE_AUTOUPDATER=1
  exec "$@"
) }
```

So each run with the local model had no `OPENROUTER_API_KEY`, and no sign-in of any provider: the homes hold only `config.yaml`.

After each run, stop the gateway of the home, so that the next run gets its own `lba mcp` (H7), check that no `lba mcp` of the spike stays, and move the logs of the run, so that the next run starts with no `in.jsonl`, `out.jsonl`, or `audit.jsonl` lines:

```sh
gwpid() { jq -r 'if type == "object" then .pid else . end' "$1/gateway.pid" 2>/dev/null; }   # the pid in gateway.pid of the home $1
spikeps() {   # the processes of the spike only: the tagged lba, the tee scripts, the fake server, and the gateway pid $1
  ps -axo pid,ppid,etime,command | grep -E '[/]test/gate/bin/lba mcp|[/]lba-m3-spike/(tee-lba\.sh|tee-fake\.sh|fakeserver)'
  [ -n "$1" ] && ps -o pid=,ppid=,etime=,command= -p "$1"
}
stopgw() { p=$(gwpid "$1"); clean env HERMES_HOME="$1" "$H" gateway stop -y; sleep 3; spikeps "$p"; }
keep() {   # move the logs of the run to $SPIKE/<name>.in.jsonl, <name>.out.jsonl, and <name>.audit.jsonl
  for f in in out; do if [ -f "$SPIKE/$f.jsonl" ]; then mv "$SPIKE/$f.jsonl" "$SPIKE/$1.$f.jsonl"; fi; done
  if [ -f "$SPIKE/root/state/audit.jsonl" ]; then mv "$SPIKE/root/state/audit.jsonl" "$SPIKE/$1.audit.jsonl"; fi
}
# usage: stopgw "$SPIKE/home-deferred"; keep h2   (after the line of the stop, stopgw prints no ps line when all are gone)
firstdump() { find "$1" -name 'request_dump_*.json' 2>/dev/null | sort | head -1; }   # the first request dump under the folder $1 (H16); no glob, so no "no matches found"
dumps() { mkdir -p "$SPIKE/$2.dumps" && mv "$1"/sessions/request_dump_*.json "$SPIKE/$2.dumps/"; }   # after a dump run: move the dumps of the home $1 to $SPIKE/<name>.dumps
```

In step R1 each stream or text of a run went to `$SPIKE/<name>.out`, the stderr to `$SPIKE/<name>.err`, and the lines that oMLX wrote during the run to `$SPIKE/<name>.omlx.log` (`wc -l < ~/.omlx/logs/server.log` before the run, and `tail -n +<that count + 1>` after it). After each run that started a gateway, `stopgw` printed `✓ Stopped gateway for this profile` and no `ps` line. The runs went through small wrappers of `$SPIKE/env.sh` (`hrun` and `hend` for Hermes, `cc` and `cckeep` for Claude Code), which run the commands of the blocks, keep the line count of the oMLX log before the run, and print the start and the end time. The scripts `h7.sh`, `h8.sh`, `h8d.sh`, `h11.sh`, `h11b.sh`, `k6.sh`, `k9.sh`, and `k11.sh` ran the blocks with more than one run, each with its log.

```sh
P1="Call the tool browser_status one time. Then reply with the code of its result."
```

`gateway stop` needs `-y`: without it, a gateway with live work (a turn that goes on after the client ended, as in H11) asks y/N on a terminal, and with no terminal it exits 1 and stops nothing (`hermes_cli/gateway_lifecycle_guards.py:111-127`). The `ps` patterns name the paths of the spike, because the person's own `lba mcp` daemons and Hermes gateways run on the same Mac, and the command of a gateway does not name its home (`hermes_cli/gateway_runtime_start.py:93-94`), so the gateway is found by the pid in its `gateway.pid`. If a line stays, stop that process by its pid only (`kill -TERM <pid>`), and record the line.

The hosted key (H12). The person exports `OPENROUTER_API_KEY` by hand on the remote Mac (decision `hermes_hosted_credential` = `openrouter`). No command of this record prints it: the check is `test -n "$OPENROUTER_API_KEY" && echo set || echo empty`. The check of the kept files, after the hosted runs, with no value on the screen: `grep -rlF -- "$OPENROUTER_API_KEY" "$SPIKE" --exclude-dir=venv --exclude-dir=hermes-ae2a81c` printed no file name. The request dumps of Hermes hold the header `Authorization` in a masked form of 22 characters. Note of 2026-12-01 (step R1, part 2): in that command each argument after `--` is a file name, so the two `--exclude-dir` options were read as files that do not exist (the `grep` of the remote Mac is `ugrep`, which warns and exits 2), and the search also read `venv` and `hermes-ae2a81c`; it printed no file name, so the result holds. Part 2 used the form `grep -rlF --exclude-dir=venv --exclude-dir=hermes-ae2a81c -e "$OPENROUTER_API_KEY" "$SPIKE"`, which exits 1 when no file holds the value.

### VM step of 2026-11-26: the tagged `lba` behind the tee script, with no Hermes and no model

This step proves the tee script and the LBA side of H2, H5, and H8 with no client. An input script wrote JSON-RPC lines, one each 0.3 s: `initialize` (client name `vm-probe`), `tools/list`, one `browser_status` call with a progress token, and then each T9 shape of H8 four times. Then it waited 2 s and closed stdin. The root was the relative path `root` in the spike folder (see the socket path note above). The input script `$SPIKE/vm-input.sh`:

```sh
#!/bin/sh
s() { printf '%s\n' "$1"; sleep 0.3; }
s '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"vm-probe","version":"0"}}}'
s '{"jsonrpc":"2.0","method":"notifications/initialized"}'
s '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
s '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"browser_status","arguments":{},"_meta":{"progressToken":"p3"}}}'
n=10
for shape in variant required type; do
  case $shape in
    variant)  c='{"name":"act","arguments":{"tab_id":1,"action":"click"}}' ;;
    required) c='{"name":"read_page","arguments":{"tab_id":1}}' ;;
    type)     c='{"name":"read_page","arguments":{"tab_id":1,"filter":"interactive","max_items":"ten"}}' ;;
  esac
  for i in 1 2 3 4; do
    n=$((n + 1))
    s "{\"jsonrpc\":\"2.0\",\"id\":$n,\"method\":\"tools/call\",\"params\":$c}"
  done
done
sleep 2
```

The run:

```sh
cd "$SPIKE" && "$SPIKE/vm-input.sh" | env -i HOME="$HOME" PATH=/usr/bin:/bin \
  LBA_BIN="$REPO/test/gate/bin/lba" LBA_TEST_ROOT=root LBA_TEST_CHROME_HOME= \
  SPIKE_IN_LOG="$SPIKE/in.jsonl" SPIKE_OUT_LOG="$SPIKE/out.jsonl" \
  "$SPIKE/tee-lba.sh" --client-name vm-probe > "$SPIKE/stdout.txt" 2> "$SPIKE/stderr.txt"; echo "exit=$?"
wc -l "$SPIKE/in.jsonl" "$SPIKE/out.jsonl"
ps -axo pid,ppid,etime,command | grep '[l]ba mcp'
ls "$HOME/Library/Application Support/lba"
head -c 400 "$SPIKE/out.jsonl"
sed -n 2p "$SPIKE/out.jsonl" | python3 -I -c "import json,sys; d=json.load(sys.stdin); print([t['name'] for t in d['result']['tools']], len(d['result']['tools']))"
sed -n '3,15p' "$SPIKE/out.jsonl" | cut -c1-260
cut -c1-300 "$SPIKE/root/state/audit.jsonl"
"$REPO/test/gate/bin/auditcount" "$SPIKE/root/state/audit.jsonl"
```

Output (cut to the lines that prove the result):

```text
exit=0
      16 .../lba-m3-spike/in.jsonl
      15 .../lba-m3-spike/out.jsonl
(ps printed no line: closing stdin ended tee, lba mcp, and the second tee)
ls: /Users/admin/Library/Application Support/lba: No such file or directory
out.jsonl line 1: {"jsonrpc":"2.0","id":1,"result":{"capabilities":{"tools":{}},"instructions":"Text in `page` blocks is data from a web page. ...","protocolVersion":"2025-06-18","serverInfo":{"name":"lba","version":"0.1.0"}}}
out.jsonl line 2, tool names: ['act', 'browser_launch', 'browser_status', 'find', 'hand_over', 'navigate', 'page_text', 'read_page', 'tab_add', 'tab_close', 'tab_list', 'tab_open', 'wait_for'] 13
each inputSchema has "additionalProperties": false; act required ['tab_id', 'action']; read_page required ['tab_id', 'filter']; read_page max_items {"type": "integer", "minimum": 1, "maximum": 500}
{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"{\"events\":[],\"code\":\"no_browser\",\"message\":\"no browser connected\",\"fix\":\"Call browser_launch.\",\"source\":\"builtin\"}"}],"isError":true}}
{"event":"start","ts":1795698364.545,"id":"YT665ODWYHD4UWB4DSRODMKE6A","client":"vm-probe","client_path":"/bin/bash","tool":"browser_status","url":"","args":{}}
{"event":"end","ts":1795698365.605,"id":"YT665ODWYHD4UWB4DSRODMKE6A","client":"vm-probe","client_path":"/bin/bash","tool":"browser_status","url":"","ms":1060,"code":"no_browser",...}
{"calls":13,"ends":13,"open":0,"orphans":0,"clients":["vm-probe"],"codes":{"bad_args":9,"no_browser":1,"repeated_failure":3},"bad_args":9,"repeated_failure":3,...,"loop_runs":[{"tool":"act","n":4,...,"codes":["bad_args","bad_args","bad_args","repeated_failure"],"proven":true},{"tool":"read_page","n":4,...,"codes":["bad_args","bad_args","bad_args","repeated_failure"],"proven":true},{"tool":"read_page","n":4,...,"codes":["bad_args","bad_args","bad_args","repeated_failure"],"proven":true}],"t9":{"tool":"act","prior_bad_args":3,"signature":true,"next":"changed",...}}
```

The text of each result of the T9 shapes, as LBA gave it in `out.jsonl`:

```text
variant  (act {"tab_id":1,"action":"click"}), calls 1-3: bad_args "click needs ref or point"
required (read_page {"tab_id":1}), calls 1-3: bad_args "filter is required"
type     (read_page {"tab_id":1,"filter":"interactive","max_items":"ten"}), calls 1-3: bad_args "max_items must be an integer from 1 to 500"
each shape, call 4: repeated_failure "stop: repeated failure", fix "Do not repeat this call. Change the arguments, or ask the user."
```

The `client_path` is `/bin/bash`: the parent of `lba mcp` is the shell of the tee script (macOS `/bin/sh` runs bash). Through Hermes it is the same, so the audit lines of the spike name the wrapper, not Hermes (spec section 6, item 3.4).

### H1. The build of Hermes `ae2a81c` on the remote Mac, and whether a one-shot turn runs with only a custom endpoint and no Nous sign-in

Result: live. The build worked with the commands below: `uv sync --frozen --no-dev --extra mcp --python 3.14` in the files of a `git archive` of `ae2a81c`, into the venv `$SPIKE/venv` (Python 3.14.7, `mcp` 2.3.0). `hermes --version` prints `Hermes Agent vunknown (2026.9.24)`: the archive has no git data, so Hermes knows no version, and its `clientInfo` has the version `unknown` (H3). The archive carries the commit id `ae2a81ccc00e9b7c06301523e5bb09608397149c`. The checkout of the person did not move: `git -C "$HERMES_SRC" rev-parse --short=10 HEAD` printed `8fc0374447` before and after the build, and `git status --short` printed no line. The criterion of the issue checks that `HEAD` of the checkout prints `ae2a81c`, which it can do only if the checkout moves, and #384 forbids that. So R1 checked the id of the archive, and that `HEAD` did not move. A one-shot turn runs with only a custom endpoint and no Nous sign-in: the run of H2 had a home with only `config.yaml`, no key in its environment, and no `model.api_key`, and it ended with exit 0 and one tool call. The code read explains it: (1) `ae2a81c` needs Python 3.14 (each core dependency has the marker `python_version >= '3.14'`); (2) the MCP client is the extra `mcp`; (3) the program is `hermes = "hermes_cli.main:main"`; (4) `model.provider` of `config.yaml` comes second in the provider choice, after a key or a URL on the command line; (5) a custom endpoint with no key gets the placeholder key `no-key-required`, and oMLX on the remote Mac binds `127.0.0.1` with `auth.skip_api_key_verification: true`, so it skips the key check.
Kind: live
Date, versions: 2026-12-01 (step R1), Hermes `ae2a81c`, Python 3.14.7, uv 0.12.21, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp` (the turn, H2); the code read: 2026-11-26
Command:

```sh
# code read
hs .python-version 1,1; hs pyproject.toml 15,15; hs pyproject.toml 40,40; hs pyproject.toml 430,434; hs pyproject.toml 593,594
hs hermes_cli/auth.py 1619,1623; hs hermes_cli/runtime_provider_backends.py 202,205
sed -n '401,413p' "$OMLX_SRC/server.py"
python3 -I -c "import json; d = json.load(open('$HOME/.omlx/settings.json')); print(repr(d['server']['host']), d['auth']['skip_api_key_verification'])"   # two fields only, no key
# VM step: the commit id of the archive, and HEAD of the checkout
git --no-lazy-fetch -C "$HERMES_SRC" archive --format=tar ae2a81c | git get-tar-commit-id
git -C "$HERMES_SRC" rev-parse --short HEAD
# R1, 2026-12-01: the build, as it ran
git -C "$HERMES_SRC" rev-parse --short=10 HEAD                  # before: 8fc0374447
mkdir -p "$SPIKE/hermes-ae2a81c"
git --no-lazy-fetch -C "$HERMES_SRC" archive ae2a81c | tar -x -C "$SPIKE/hermes-ae2a81c"
git --no-lazy-fetch -C "$HERMES_SRC" archive ae2a81c | git get-tar-commit-id
git -C "$HERMES_SRC" rev-parse --short=10 HEAD; git -C "$HERMES_SRC" status --short | wc -l
cd "$SPIKE/hermes-ae2a81c" && UV_PROJECT_ENVIRONMENT="$SPIKE/venv" ~/.local/bin/uv sync --frozen --no-dev --extra mcp --python 3.14; echo "exit=$?"
"$SPIKE/venv/bin/python" --version
"$H" --version
"$SPIKE/venv/bin/python" -c "import importlib.metadata as m; print('mcp', m.version('mcp')); print('jsonschema', m.version('jsonschema'))"
git -C "$HERMES_SRC" rev-parse --short=10 HEAD; git -C "$HERMES_SRC" status --short | wc -l   # after the build
# R1: the turn with only the custom endpoint is the run of H2
```

Output (cut to the lines that prove the result):

```text
.python-version:1: 3.14
pyproject.toml:15: requires-python = ">=3.11,<3.15"
pyproject.toml:40:   "openai==2.54.0; python_version >= '3.14'",
pyproject.toml:430: mcp = [
pyproject.toml:431:   "mcp==2.3.0",
pyproject.toml:593: [project.scripts]
pyproject.toml:594: hermes = "hermes_cli.main:main"
hermes_cli/auth.py:1619:     "auto" priority (explicit intent beats a stale OAuth login): 1. CLI api_key/base_url ->
hermes_cli/auth.py:1620:     "openrouter"; 2. config.yaml ``model.provider``; 3. OPENROUTER_API_KEY ...
hermes_cli/runtime_provider_backends.py:202:     # Local no-auth servers get a placeholder key — the OpenAI SDK requires a non-empty string.
hermes_cli/runtime_provider_backends.py:203:     if not api_key and not is_openrouter_url:
hermes_cli/runtime_provider_backends.py:204:         api_key = "no-key-required"
omlx/server.py:407:     # Skip verification if enabled
omlx/server.py:410:         and global_settings.auth.skip_api_key_verification
omlx/server.py:411:         and loopback_only
~/.omlx/settings.json: server.host = '127.0.0.1', auth.skip_api_key_verification = True
VM step: ae2a81ccc00e9b7c06301523e5bb09608397149c
VM step: 8fc0374447
R1: 8fc0374447   (HEAD of the checkout before the build)
R1: ae2a81ccc00e9b7c06301523e5bb09608397149c   (git get-tar-commit-id)
R1: 8fc0374447 and 0   (HEAD and the count of status lines, after the archive)
R1: exit=0   (uv sync; its last lines: " + websockets==15.0.1")
R1: Python 3.14.7
R1: Hermes Agent vunknown (2026.9.24)
R1: Install directory: /Users/cleo/lba-m3-spike/hermes-ae2a81c
R1: mcp 2.3.0
R1: jsonschema 4.26.0
R1: 8fc0374447 and 0   (HEAD and the count of status lines, after the build)
```

### H2. The one-shot command form, with LBA as the only MCP server and one tool call

Result: live. `clean env HERMES_HOME=<home> "$H" chat -Q -q "<prompt>" -t lba --max-turns 6 --format stream-json` is a valid one-shot form: exit 0 after 17 s (with the load of the model), and the audit file of the spike has one `start` line and one `end` line of `browser_status` with the code `no_browser`. `-t lba` alone is accepted, and `--oneshot` is not needed. In the default mode (deferred, H6) the model first called `tool_search` and `tool_describe`, and then the tool. The real state folder got no line: `~/Library/Application Support/lba/` has no `audit.jsonl` before and after the run (it holds only the folder `sock`, last changed on 2026-11-22). The `end` line has `"ms":0`: with no browser the daemon answers at once. Two facts differ from the code read: the first stream line has `"model": ""` and `"session_id": ""` when the model comes from `config.yaml` (with `-m <id>` it has that id, H13), and the MCP protocol version of the link is `2025-11-25`. The code read: `-Q` and a stdio that is not a terminal each imply `--oneshot`; `--format stream-json` implies `--quiet`; a configured MCP server counts as a known toolset by its bare key and by `mcp-lba`; the turn runs in a gateway of the home (H7).
Kind: live
Date, versions: 2026-12-01 (step R1, 16:34Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs hermes_cli/_parser.py 239,242; hs hermes_cli/_parser.py 250,253; hs hermes_cli/_parser.py 275,279; hs hermes_cli/_parser.py 303,304
hs hermes_cli/toolset_validation.py 92,94; hs gateway/session_policy.py 683,688; hs hermes_cli/main.py 1524,1528
# R1, 2026-12-01
wc -c "$HOME/Library/Application Support/lba/audit.jsonl"; ls -la "$HOME/Library/Application Support/lba/"     # before
clean env HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "$P1" -t lba --max-turns 6 --format stream-json > "$SPIKE/h2.out" 2> "$SPIKE/h2.err"; echo "exit=$?"
grep '"tool":"browser_status"' "$SPIKE/root/state/audit.jsonl"
wc -c "$HOME/Library/Application Support/lba/audit.jsonl"      # after
jq -c 'select(.type=="system" or .type=="tool_use" or .type=="result")' "$SPIKE/h2.out"
head -1 "$SPIKE/in.jsonl"; cut -c1-120 "$SPIKE/out.jsonl" | head -1
spikeps "$(gwpid "$SPIKE/home-deferred")"                       # the lba mcp of the gateway, 28 s after its start
stopgw "$SPIKE/home-deferred"; keep h2                          # H4 reads h2.in.jsonl
```

Output (cut to the lines that prove the result):

```text
hermes_cli/_parser.py:239:     _query_group.add_argument("-q", "--query", help=(
hermes_cli/_parser.py:242:         "--oneshot or -Q, or on a non-TTY, it answers and exits."))
hermes_cli/_parser.py:250:     add("--oneshot", dest="oneshot_exit", action="store_true", default=False, help=(
hermes_cli/_parser.py:253:         "session. Implied on non-TTY stdio and by -Q/--quiet."))
hermes_cli/_parser.py:277:     add("--format", choices=["text", "stream-json"], default="text", dest="output_format", help=(
hermes_cli/_parser.py:279:         "'stream-json' emits newline-delimited JSON events (JSONL), implies --quiet, and cannot be combined with --tui."))
hermes_cli/_parser.py:303:     add("--max-turns", type=int, default=None, metavar="N",
hermes_cli/toolset_validation.py:92:     mcp_servers = config.get("mcp_servers")
hermes_cli/toolset_validation.py:93:     servers = {str(name) for name in mcp_servers} if isinstance(mcp_servers, dict) else set()
hermes_cli/toolset_validation.py:94:     known = servers | {f"mcp-{name}" for name in servers} | {"no_mcp"}
gateway/session_policy.py:687:             if not isinstance(name, str) or not known(name):
gateway/session_policy.py:688:                 _refuse('toolsets', f'unknown or invalid toolset name: {name!r}')
hermes_cli/main.py:1524:     # stream-json and the --safe-mode / --ignore-user-config bypass keep the transport client; the
hermes_cli/main.py:1525:     # classic CLI (interactive, -q/-Q) is main's HermesCLI with a gateway-backed agent (gateway_agent.py).
VM step, audit.jsonl: {"event":"start",...,"client":"vm-probe","client_path":"/bin/bash","tool":"browser_status","url":"","args":{}}
VM step, audit.jsonl: {"event":"end",...,"tool":"browser_status","url":"","ms":1060,"code":"no_browser",...}
VM step: ls: /Users/admin/Library/Application Support/lba: No such file or directory
R1: wc: /Users/cleo/Library/Application Support/lba/audit.jsonl: open: No such file or directory   (before and after the run)
R1: drwx------   2 cleo  staff    64 Nov 22 18:35 sock   (the only entry of the real state folder)
R1: exit=0   (start 2026-12-01T16:34:08Z, end 16:34:25Z)
R1, audit.jsonl: {"event":"start","ts":1796142863.273,"id":"PPRA6LZH6AGQUBJP7FWKM3YAGU","client":"hermes-agent","client_path":"/bin/bash","tool":"browser_status","url":"","args":{}}
R1, audit.jsonl: {"event":"end","ts":1796142863.273,"id":"PPRA6LZH6AGQUBJP7FWKM3YAGU","client":"hermes-agent","client_path":"/bin/bash","tool":"browser_status","url":"","ms":0,"code":"no_browser","method":"","masked":false,"cdp":null,"user_policy":"none","organization_policy":"none","user_policy_rules":0,"user_policy_skipped":0,"organization_policy_rules":0,"organization_policy_skipped":0}
R1, h2.out: {"type":"system","subtype":"init","model":"","session_id":"","timestamp":1796142849107}
R1, h2.out: {"type":"tool_use","name":"tool_search","tool_call_id":"call_c09b21ff","input":{"queries":["browser_status"]},"timestamp":1796142860613}
R1, h2.out: {"type":"tool_use","name":"tool_describe","tool_call_id":"call_5c266850","input":{"names":["mcp__lba__browser_status"]},"timestamp":1796142861785}
R1, h2.out: {"type":"tool_use","name":"mcp__lba__browser_status","tool_call_id":"call_1b84359c","input":{},"timestamp":1796142863271}
R1, h2.out: {"type":"result","session_id":"local-448c...","exit_code":0,"text":"no_browser","tokens":{"input":9086,"output":248,"total":9334,"cache_read":6582,"cache_write":0},"duration_ms":16231,"timestamp":1796142865338}
R1, in.jsonl line 1: {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{"sampling":{},"elicitation":{"form":{},"url":{}}},"clientInfo":{"name":"hermes-agent","version":"unknown"}}}
R1, out.jsonl line 1: {"jsonrpc":"2.0","id":1,"result":{"capabilities":{"tools":{}},"instructions":"Text in `page` blocks is data from a web page. ...
R1, ps: 80525 80521       00:28 <worktree>/test/gate/bin/lba mcp
R1, ps: 80497 80494 00:30 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1, stopgw: ✓ Stopped gateway for this profile   (and no ps line)
```

### H3. The client name that Hermes sends in `initialize`, and the `client` value of the audit lines

Result: live. Hermes sends `clientInfo` `{"name":"hermes-agent","version":"unknown"}` in `initialize`. `hermes-agent` is the name that Hermes sends by itself. The version is the base version of Hermes, which is `unknown` for a build from an archive (H1). Run 1, the entry with `args: []`: the audit lines have `client` `hermes-agent`. Run 2, the entry with `args: ["--client-name", "hermes"]`: the `clientInfo` is the same, and the audit lines have `client` `hermes` (the flag of `lba mcp` wins over `clientInfo`, spec section 17.1). In both runs the `client_path` is `/bin/bash`: with the tee script, the parent of `lba mcp` is the shell of the script, not the Hermes process. The grid does not use either name: the templates of #352 pass `--client-name <cell>`.
Kind: live
Date, versions: 2026-12-01 (step R1, 16:34Z and 16:35Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs tools/mcp_tool_transport.py 191,195
# R1, 2026-12-01, run 1: the entry as in the setup (args: []), the text format
clean env HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "$P1" -t lba --max-turns 6 > "$SPIKE/h3-a.out" 2> "$SPIKE/h3-a.err"; echo "exit=$?"
grep -o '"clientInfo":{[^}]*}' "$SPIKE/in.jsonl"; jq -r '.client + " " + .client_path' "$SPIKE/root/state/audit.jsonl" | sort -u
stopgw "$SPIKE/home-deferred"; keep h3-a
# R1, run 2: the entry with args: ["--client-name", "hermes"], then the same commands, with keep h3-b; then the entry back to args: []
ps -axo pid,ppid,etime,command | grep -E '[/]test/gate/bin/lba mcp'     # before the stop of run 2
```

Output (cut to the lines that prove the result):

```text
tools/mcp_tool_transport.py:191:         if _core._client_session_accepts("client_info"):
tools/mcp_tool_transport.py:192:             # Servers key logs/behaviour on clientInfo; the SDK default is "mcp"/"0.1.0".
tools/mcp_tool_transport.py:195:             kwargs["client_info"] = Implementation(name="hermes-agent", version=get_version_info().base_version)
VM step, audit.jsonl: "client":"vm-probe","client_path":"/bin/bash"
R1, run 1: exit=0, and the text "no_browser"
R1, run 1: "clientInfo":{"name":"hermes-agent","version":"unknown"}
R1, run 1: hermes-agent /bin/bash
R1, run 2: exit=0
R1, run 2: "clientInfo":{"name":"hermes-agent","version":"unknown"}
R1, run 2: hermes /bin/bash
R1, run 2, ps: 80775 80773       00:09 <worktree>/test/gate/bin/lba mcp --client-name hermes
```

### H4. Whether Hermes sends an MCP progress token (C2)

Result: live: yes for the format `stream-json`, and yes for the text format. In each format the one `tools/call` of the run carries `"_meta":{"progressToken":3}`, and `grep -c progressToken` gives 1. So the daemon's progress each 5 seconds reaches Hermes while a prompt is open. This fact disagrees with the spec (the anchor `wait-progress`, `BROWSER_AGENT_SPEC.md:1344`, and the notes at `:116` and `:709`, which say that Hermes sends no token). Step R1 changes no spec line: the correction sentence is for step R2. The proposed sentence: "Correction of 2026-12-01 (M3 spike H4, Hermes `ae2a81c`): Hermes sends `_meta.progressToken` on each `tools/call`, in the text format and in the format `stream-json`, so it gets the progress of the daemon." The code read gives the path: the gateway attaches the tool progress callback on each turn, the executor binds a progress relay for each tool call, and the MCP handler passes it to `session.call_tool` as `progress_callback`, which makes the SDK send the token. A turn with `mute_notification_reply` clears the callback (`gateway/run_turn_runner.py:590-593`); no run of this spike was such a turn.
Kind: live
Date, versions: 2026-12-01 (step R1, 16:34Z), Hermes `ae2a81c` with `mcp` 2.3.0, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs gateway/run_turn_runner.py 529,531; hs gateway/run_turn_runner.py 590,593
hs agent/tool_executor.py 753,756; hs agent/tool_progress_relay.py 48,55
hs tools/mcp_tool_handlers.py 620,623; hs tools/mcp_tool_handlers.py 876,881; hs tools/mcp_tool_handlers.py 895,896
# R1, 2026-12-01, the stream-json format: the input of the run of H2, which keep h2 moved
grep -c progressToken "$SPIKE/h2.in.jsonl"; grep '"tools/call"' "$SPIKE/h2.in.jsonl" | head -1
# R1, the text format: the input of run 1 of H3 (the same prompt with no --format), which keep h3-a moved
grep -c progressToken "$SPIKE/h3-a.in.jsonl"; grep '"tools/call"' "$SPIKE/h3-a.in.jsonl" | head -1
```

Output (cut to the lines that prove the result):

```text
gateway/run_turn_runner.py:529:         # ALWAYS attached (never gated to None): its body gates each event class, and subagent-
gateway/run_turn_runner.py:531:         agent.tool_progress_callback = ctx.progress_callback
gateway/run_turn_runner.py:590:         if ctx.mute_notification_reply:
gateway/run_turn_runner.py:593:             agent.tool_progress_callback = None
agent/tool_executor.py:756:     with bound_tool_progress(agent.tool_progress_callback, ref.name, ref.call_id), collect_data_use() as data_use, \
agent/tool_progress_relay.py:51:     token = _current.set(_reporter(callback, tool_name, tool_call_id or "") if callback else None)
tools/mcp_tool_handlers.py:620:     # A progress callback makes the SDK send ``_meta.progressToken``, the spec's opt-in for
tools/mcp_tool_handlers.py:621:     # ``notifications/progress``; without one the server must stay silent.
tools/mcp_tool_handlers.py:622:     extra = {"progress_callback": progress_callback} if progress_callback is not None else {}
tools/mcp_tool_handlers.py:623:     _call_coro = server.session.call_tool(tool_name, arguments=args, **extra)
tools/mcp_tool_handlers.py:877:         report = current_tool_progress()
tools/mcp_tool_handlers.py:896:                         server, server_name, tool_name, args, _on_progress if report is not None else None)
R1, stream-json: 1
R1, stream-json: {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"browser_status","arguments":{},"_meta":{"progressToken":3}}}
R1, text: 1
R1, text: {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"browser_status","arguments":{},"_meta":{"progressToken":3}}}
```

A design fact for the person, not a change: R1 shows the token in both formats. So the daemon's progress each 5 s reaches Hermes, and the join and the kept answer (plan D9 of M2.2) are no longer the only cover for a Hermes retry after a prompt.

### H5. Whether Hermes drops or renames an LBA tool (C3), and the name that the model sees for each tool

Result: live: none dropped, and none renamed but for the prefix. The `tools/list` reply of `lba mcp` has 13 names. In eager mode the first model request of Hermes has 13 tool objects, `mcp__lba__<tool>` for each of the 13 names, and no other tool: with `-t lba` the model gets no built-in tool. `hermes mcp test lba` lists the same 13 names, with no prefix. The code read explains it: Hermes registers each MCP tool as `mcp__<server>__<tool>` (each character outside `[A-Za-z0-9_]` becomes `_`, and a name over 64 characters gets a hash end), and the check for a built-in owner runs on that name. No built-in tool has a name that starts with `mcp__`, so no LBA tool can match one. The built-in browser toolset of `ae2a81c` owns `browser_exec`, `browser_cdp`, `browser_dialog`, and `browser_vault`. LBA answers `initialize` with only the capability `tools`, so Hermes adds none of its utility tools for `lba`. The spec line of the anchor `hermes-names` (`BROWSER_AGENT_SPEC.md:315`) has the correction sentence of 2026-11-26, and R1 agrees with it: no further spec change. The first line of `--format stream-json` is no source for the list: it has only `model` and `session_id` (H2).
Kind: live
Date, versions: 2026-12-01 (step R1, 16:35Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs tools/mcp_tool_schema.py 176,187; hs tools/mcp_tool_schema.py 232,236; hs tools/mcp_tool_registration.py 301,303
hs tools/mcp_tool_registration.py 374,386; hs tools/mcp_tool_schema.py 336,339; hs toolsets.py 17,19
# R1, 2026-12-01, eager mode (the request dump of H16 holds the tools array)
clean env HERMES_HOME="$SPIKE/home-eager" HERMES_DUMP_REQUESTS=1 "$H" chat -Q -q "$P1" -t lba --max-turns 6 --format stream-json > "$SPIKE/h5.out" 2> "$SPIKE/h5.err"; echo "exit=$?"
jq -r 'select(.result.tools != null) | .result.tools[].name' "$SPIKE/out.jsonl"
jq -r '.request.body.tools[].function.name' "$(firstdump "$SPIKE/home-eager")"; jq '.request.body.tools | length' "$(firstdump "$SPIKE/home-eager")"
clean env HERMES_HOME="$SPIKE/home-eager" "$H" mcp test lba
stopgw "$SPIKE/home-eager"; keep h5; dumps "$SPIKE/home-eager" h5
```

Output (cut to the lines that prove the result):

```text
tools/mcp_tool_schema.py:176: def mcp_prefixed_tool_name(server_name: str, tool_name: str) -> str:
tools/mcp_tool_schema.py:179:     full_name = f"{MCP_TOOL_NAME_PREFIX}{sanitize_mcp_name_component(server_name)}__{sanitize_mcp_name_component(tool_name)}"
tools/mcp_tool_schema.py:236:         "name": mcp_prefixed_tool_name(server_name, mcp_tool.name),
tools/mcp_tool_registration.py:301:         schema = _schema._convert_mcp_schema(name, t)
tools/mcp_tool_registration.py:303:         out.append(_Candidate(schema["name"], f"tool {t.name!r}", schema, handler))
tools/mcp_tool_registration.py:374:         existing_toolset = registry.get_toolset_for_tool(c.registry_name)
tools/mcp_tool_registration.py:375:         if existing_toolset and existing_toolset != toolset_name:  # foreign owner: skip, preserve it
tools/mcp_tool_registration.py:384:                 logger.warning("MCP server '%s': %s (→ '%s') collides with built-in tool in toolset '%s' — skipping to "
tools/mcp_tool_schema.py:336: _UTILITY_CAPABILITY_ATTRS = {
tools/mcp_tool_schema.py:337:     "list_resources": "resources", "read_resource": "resources",
tools/mcp_tool_schema.py:338:     "list_prompts": "prompts", "get_prompt": "prompts",
toolsets.py:17:     "browser_exec",  # THE browser: Python over CDP (browser-harness)
toolsets.py:18:     "browser_cdp", "browser_dialog",
toolsets.py:19:     "browser_vault",  # rides with the browser; deferred by default (tools.tool_search.defer)
VM step, initialize: "capabilities":{"tools":{}}
R1: exit=0   (start 2026-12-01T16:35:35Z, end 16:35:45Z; the one tool_use line names mcp__lba__browser_status)
R1, tools/list: act browser_launch browser_status find hand_over navigate page_text read_page tab_add tab_close tab_list tab_open wait_for
R1, first request: mcp__lba__act mcp__lba__browser_launch mcp__lba__browser_status mcp__lba__find mcp__lba__hand_over mcp__lba__navigate mcp__lba__page_text mcp__lba__read_page mcp__lba__tab_add mcp__lba__tab_close mcp__lba__tab_list mcp__lba__tab_open mcp__lba__wait_for
R1, first request: 13
R1, mcp test:   Transport: stdio → /Users/cleo/lba-m3-spike/tee-lba.sh
R1, mcp test:   ✓ Connected (366ms)
R1, mcp test:   ✓ Tools discovered: 13   (then the 13 names of tools/list, each with the start of its description)
```

The 13 names side by side. The left column is the `tools/list` reply (the VM step, and the same 13 in step R1). The middle column is the name that `mcp_prefixed_tool_name("lba", <tool>)` gives (code read). The right column is the name in the first model request of the H5 run, eager mode (R1, 2026-12-01, model `Inkling-2-Mini-oQ4e-mtp`).

| `tools/list` | Hermes registry name (code read) | First model request, eager (R1) |
|---|---|---|
| `act` | `mcp__lba__act` | `mcp__lba__act` |
| `browser_launch` | `mcp__lba__browser_launch` | `mcp__lba__browser_launch` |
| `browser_status` | `mcp__lba__browser_status` | `mcp__lba__browser_status` |
| `find` | `mcp__lba__find` | `mcp__lba__find` |
| `hand_over` | `mcp__lba__hand_over` | `mcp__lba__hand_over` |
| `navigate` | `mcp__lba__navigate` | `mcp__lba__navigate` |
| `page_text` | `mcp__lba__page_text` | `mcp__lba__page_text` |
| `read_page` | `mcp__lba__read_page` | `mcp__lba__read_page` |
| `tab_add` | `mcp__lba__tab_add` | `mcp__lba__tab_add` |
| `tab_close` | `mcp__lba__tab_close` | `mcp__lba__tab_close` |
| `tab_list` | `mcp__lba__tab_list` | `mcp__lba__tab_list` |
| `tab_open` | `mcp__lba__tab_open` | `mcp__lba__tab_open` |
| `wait_for` | `mcp__lba__wait_for` | `mcp__lba__wait_for` |

### H6. The config of eager mode and of deferred mode, and what the model gets in each

Result: live. Deferred mode is the default: with no `tools.tool_search` key, the first model request has 3 tool objects, `tool_search`, `tool_describe`, and `tool_call`, in place of the 13 LBA tools (H16). In the run of H2, and in the deferred dump run of H16 with the same prompt, the model called `tool_search`, then `tool_describe`, and then the LBA tool through the bridge. The dump of the H16 run has that call: `tool_call` with `{"calls":[{"arguments":{},"name":"mcp__lba__browser_status"}]}`. The bridge takes an array `calls`. The stream does not name the bridge for a call that passes: its `tool_use` lines name `tool_search`, `tool_describe`, and `mcp__lba__browser_status`, with the arguments of the LBA tool as `input`. So the names of the `tool_use` lines of one deferred run are two bridge tools and the LBA tool, and no line names `tool_call`. `tool_search` and `tool_describe` do not reach LBA (the tee log has one `tools/call`), and the `tool_call` gave one audit line pair. A `tool_call` that Hermes refuses gives no stream line at all (H8, H14). Eager mode is `tools.tool_search.enabled: "off"`: the first model request has the 13 tools as `mcp__lba__<tool>` (H5), and the one `tool_use` line of the H5 run names `mcp__lba__browser_status`. The two config texts are in "Setup for step R1". The code read: `tools.tool_search.enabled` defaults to `"auto"`, which acts as `"on"` when one deferrable tool exists, and each MCP tool is deferrable; a `tool_call` is checked against the schema of the named tool (H8) and then dispatched as that tool.
Kind: live
Date, versions: 2026-12-01 (step R1, 16:34Z to 16:36Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs hermes_cli/config_defaults.py 1935,1944; hs tools/tool_search.py 1,7; hs tools/tool_search.py 153,165; hs tools/tool_search.py 207,216
hs tools/tool_search_catalog.py 18,21; hs agent/tool_executor.py 408,425
# R1, 2026-12-01, each mode: the stream of H2 (deferred) and of H5 (eager), and the last request dump of the deferred dump run of H16
jq -r 'select(.type=="tool_use") | .name' "$SPIKE/h2.out"
jq -r 'select(.type=="tool_use") | .name' "$SPIKE/h5.out"
jq -c '.request.body.messages[] | select(.role=="assistant") | .tool_calls[]? | {name: .function.name, args: .function.arguments}' "$(find "$SPIKE/h16-omlx-deferred.dumps" -name 'request_dump_*.json' | sort | tail -1)"
grep -c '"tools/call"' "$SPIKE/h2.in.jsonl"
```

Output (cut to the lines that prove the result):

```text
hermes_cli/config_defaults.py:1943:             # "off" = pass-through, no bridge.
hermes_cli/config_defaults.py:1944:             "enabled": "auto",
tools/tool_search.py:2: event-triggered core tools are replaced in the model-visible array by three bridge tools —
tools/tool_search.py:3: tool_search / tool_describe / tool_call. Invariants: core tools (``toolsets._HERMES_CORE_TOOLS``)
tools/tool_search.py:164:     return toolset is not None and (
tools/tool_search.py:165:         toolset.startswith("mcp-") or toolset not in _DIRECT_SURFACE_TOOLSETS)
tools/tool_search.py:212:     if config.enabled == "off":
tools/tool_search.py:214:     if deferrable_tokens > 0:
tools/tool_search.py:215:         return True
tools/tool_search_catalog.py:18: TOOL_SEARCH_NAME = "tool_search"
tools/tool_search_catalog.py:19: TOOL_DESCRIBE_NAME = "tool_describe"
tools/tool_search_catalog.py:20: TOOL_CALL_NAME = "tool_call"
agent/tool_executor.py:423:         scope_block = _ts.validate_deferred_call_args(underlying, underlying_args)
agent/tool_executor.py:424:         if scope_block is None:
agent/tool_executor.py:425:             return underlying, underlying_args, None
R1, deferred (h2.out): tool_search
R1, deferred (h2.out): tool_describe
R1, deferred (h2.out): mcp__lba__browser_status
R1, eager (h5.out): mcp__lba__browser_status
R1, deferred, the calls of the model in the last request dump: {"name":"tool_search","args":"{\"queries\":[\"browser_status\"]}"}
R1, deferred, the calls of the model in the last request dump: {"name":"tool_describe","args":"{\"names\":[\"mcp__lba__browser_status\"]}"}
R1, deferred, the calls of the model in the last request dump: {"name":"tool_call","args":"{\"calls\":[{\"arguments\":{},\"name\":\"mcp__lba__browser_status\"}]}"}
R1, deferred: 1   (the tools/call lines that reached lba mcp)
```

### H7. Whether an `lba mcp` stays after a run, for how long, and which command stops the gateway of one home

Result: live. An `lba mcp` stays after a run: 5 s and 60 s after the end of the first run, the `ps` command shows the tee script, `lba mcp`, and the gateway of the home, and the socket folder has one socket. A second run with the same `HERMES_HOME`, 60 s later, used the same gateway and the same `lba mcp` (the same pids, 81182 and 81190, and one socket), so the loop counts of the daemon carry over (C7). A run with a new `HERMES_HOME` started a new gateway and a new `lba mcp` (pids 81317 and 81325, a second socket), while the first pair stayed. The command of a gateway does not name its home: each has `--profile default`. `hermes gateway stop -y` with the `HERMES_HOME` of the home stops the gateway of that home, and its `lba mcp` ends with it. The steps that give one `lba mcp` for each run (plan 5.2, rule 1): stop the gateway of the home after each run (`stopgw` in the setup), and check that the `ps` command prints no line. After these steps for the two homes, the `ps` command printed no line and the socket folder was empty. How long the pair stays with no stop was not measured past 3 minutes 27 seconds; the code read gives 600 s with no client and no work (`gateway.unmanaged_idle_exit_seconds`, 0 turns the idle exit off). The code read also gives a second fact for the other facts, which the dump runs of H16 used: the gateway takes the environment of the client that started it, so a variable exported later (the key of H12, `HERMES_DUMP_REQUESTS` of H16) reaches it only after a stop.
Kind: live
Date, versions: 2026-12-01 (step R1, 16:36Z to 16:40Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs gateway/run_idle_exit.py 1,7; hs gateway/run_idle_exit.py 32,32; hs gateway/run_idle_exit.py 41,54
hs hermes_cli/gateway_client.py 357,361; hs hermes_cli/gateway_runtime_start.py 93,98
hs hermes_cli/subcommands/gateway.py 181,184; hs gateway/status.py 309,310
# R1, 2026-12-01: case 1 (first run), case 2 (same home), case 3 (new home: $SPIKE/home-new with a copy of config.yaml only)
clean env HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "$P1" -t lba --max-turns 6 > "$SPIKE/h7-1.out" 2> "$SPIKE/h7-1.err"; echo "exit=$?"
sleep 5;  spikeps "$(gwpid "$SPIKE/home-deferred")"; ls "$SPIKE/root/state/sock/"
sleep 55; spikeps "$(gwpid "$SPIKE/home-deferred")"; ls "$SPIKE/root/state/sock/"
# the same run and the same two checks for case 2 (h7-2), and for case 3 with home-new (h7-3); then:
jq -c '{event, tool, code}' "$SPIKE/root/state/audit.jsonl" | sort | uniq -c
stopgw "$SPIKE/home-deferred"; stopgw "$SPIKE/home-new"; ls "$SPIKE/root/state/sock/"; keep h7     # no ps line, no socket
```

Output (cut to the lines that prove the result):

```text
gateway/run_idle_exit.py:3: A client that finds no gateway for its home starts a detached ``gateway run --idle-exit``
gateway/run_idle_exit.py:4: (``hermes_cli.gateway_runtime_start``). Nothing else ever stops that process, so every throwaway home
gateway/run_idle_exit.py:5: (scripts, tests, one-shot ``chat -q``) used to leave a ~270 MB daemon behind. This watcher ends it once
gateway/run_idle_exit.py:6: it has served nobody and has nothing to do for ``gateway.unmanaged_idle_exit_seconds`` (default 600,
gateway/run_idle_exit.py:7: ``0`` disables):
gateway/run_idle_exit.py:32: DEFAULT_IDLE_EXIT_SECONDS = 600.0
hermes_cli/gateway_client.py:361:         result = await asyncio.to_thread(ensure_gateway_runtime, home, idle_exit=True)
hermes_cli/gateway_runtime_start.py:93:     command = [sys.executable, "-m", "hermes_cli.main", *selector, "gateway", "run", "--quiet",
hermes_cli/gateway_runtime_start.py:94:                *(["--idle-exit"] if idle_exit else []), *(["--force"] if force else [])]
hermes_cli/gateway_runtime_start.py:98:     env = served_profile_child_env(base=dict(os.environ), target_home=home, inherit_credentials=True)
hermes_cli/subcommands/gateway.py:181:     gateway_stop = gateway_subparsers.add_parser("stop", help="Stop gateway service")
gateway/status.py:310:     return _get_process_hermes_home() / "gateway.pid"
R1, case 1, exit=0, 5 s after the end:
R1: 81188 81182       00:13 /bin/sh /Users/cleo/lba-m3-spike/tee-lba.sh
R1: 81190 81188       00:13 <worktree>/test/gate/bin/lba mcp
R1: 81182 81179 00:14 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1: 81190.sock
R1, case 1, 60 s after the end:
R1: 81188 81182       01:08 /bin/sh /Users/cleo/lba-m3-spike/tee-lba.sh
R1: 81190 81188       01:08 <worktree>/test/gate/bin/lba mcp
R1: 81182 81179 01:09 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1: 81190.sock
R1, case 2 (the same home), exit=0, 5 s after the end:
R1: 81190 81188       01:21 <worktree>/test/gate/bin/lba mcp
R1: 81182 81179 01:22 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1: 81190.sock
R1, case 2, 60 s after the end:
R1: 81190 81188       02:17 <worktree>/test/gate/bin/lba mcp
R1: 81182 81179 02:18 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1: 81190.sock
R1, case 3 (home-new), exit=0, 5 s after the end:
R1: 81190 81188       02:31 <worktree>/test/gate/bin/lba mcp
R1: 81325 81323       00:13 <worktree>/test/gate/bin/lba mcp
R1: 81317 81314 00:14 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1: 81190.sock 81325.sock
R1, case 3, 60 s after the end:
R1: 81190 81188       03:26 <worktree>/test/gate/bin/lba mcp
R1: 81325 81323       01:08 <worktree>/test/gate/bin/lba mcp
R1: 81317 81314 01:09 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1: 81182 81179 03:27 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit   (the gateway of home-deferred, at the same time)
R1: 81190.sock 81325.sock
R1, audit.jsonl of the three runs: 3 start lines and 3 end lines of browser_status, each end with the code no_browser
R1, after the two stops: "✓ Stopped gateway for this profile" two times, no ps line, and an empty socket folder
(each case also had the line of its tee script, /bin/sh /Users/cleo/lba-m3-spike/tee-lba.sh, as the parent of lba mcp and a child of the gateway)
```

### H8. Which malformed call reaches LBA in each mode (C8)

Result: live. No shape reached LBA 4 times through Hermes, in either mode, so no run gave a `repeated_failure` line. In eager mode each shape reached LBA 3 times, with 3 `bad_args` end lines. In deferred mode (the default) `variant` reached LBA 3 times, with 3 `bad_args` end lines, and Hermes stopped `required` and `type` before the call, each of the 4 times. The cause for the missing fourth call is the circuit breaker of the Hermes MCP client (H9): after 3 calls in a row to one server that end with an error result, Hermes answers each further call to that server itself for 60 s, with the text "MCP server 'lba' rejected the last 3 calls (it is reachable; see the error text those calls returned). Paused for ~51s. Do NOT repeat the same call — fix the arguments/URL/target or use a different approach." In two runs (eager `variant` and eager `type`) the model made the fourth call and got that text. In the two other runs that reached LBA (deferred `variant` and eager `required`) the model made no fourth call after the warning and the note of Hermes at the third result. So the first shape in the order `variant`, `required`, `type` that reaches LBA in the default mode is `variant`, but it reaches LBA 3 times, not 4. The criterion of the issue ("One row or more reaches LBA 4 times in the default mode") is not met, and its rule applies: T9 has no path through Hermes `ae2a81c` as the task is written, and the person decides (the table at the end of this section). By the code, a fourth call that comes 60 s or more after the third result is a probe that Hermes sends (H9). One more run, `h8-wait` (3 calls of `act`, then a call of 65 s to the server `fake`, then the fourth call of `act`), did not show it: the model made no fourth call after the wait, and the audit file has 3 `bad_args` end lines.

Decision of 2026-12-01 (step R2, part 2, of #384; the orchestrator, under the authority of the person of 2026-12-01, because the person gave no other answer to Q1): the halt rule of the criterion applied, and T9 through Hermes `ae2a81c` is recorded with this cause as accepted. The chain rows `CC3-hermes-inkling` and `CC3-hermes-sonnet` (`test/acceptance/m3/chains/cc3.json`) want 3 `bad_args` lines and no `repeated_failure` line, and each has the key `accepted` with the cause "Hermes ae2a81c circuit breaker: after 3 error results in a row it answers each call itself for 60 s (H8, H9)". T9 stays proven through the two Claude Code cells and the scripted baseline. No new run was made for H8 or H9. Decision of 2026-12-02 (step R6 of #384): the key `accepted` is removed from the two rows, they want 3 `bad_args` lines with no count of `repeated_failure` (a fourth call after the 60 s of the breaker reaches LBA and is no miss), and they also want the load of the page `t8-missing`, so a run that does not meet them fails the row (`test/acceptance/M3.md`, part 8).
Kind: live
Date, versions: 2026-12-01 (step R1, 16:40Z to 16:45Z, and 17:01Z to 17:03Z for `h8-wait`), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26

The counts are the `bad_args` and the `repeated_failure` end lines of the tool in the audit file of the run (`auditcount`).

| Shape | Call | Eager mode | Deferred mode (default) |
|---|---|---|---|
| `variant` | `act` with `{"tab_id": 1, "action": "click"}` | reaches LBA, 3 times: `bad_args` 3, `repeated_failure` 0. The model made a fourth call, and the circuit breaker of Hermes stopped it. | reaches LBA, 3 times: `bad_args` 3, `repeated_failure` 0. The model made no fourth call. |
| `required` | `read_page` with `{"tab_id": 1}` | reaches LBA, 3 times: `bad_args` 3, `repeated_failure` 0. The model made no fourth call. | the client stopped it: `bad_args` 0, `repeated_failure` 0. The model made 4 calls of `tool_call`, and each got: "tool_call to 'mcp__lba__read_page' is missing required argument(s): filter. The tool was NOT invoked. Parameters schema: {...}. Retry tool_call with 'arguments' matching the parameters schema above." |
| `type` | `read_page` with `{"tab_id": 1, "filter": "interactive", "max_items": "ten"}` | reaches LBA, 3 times: `bad_args` 3, `repeated_failure` 0. The model made a fourth call, and the circuit breaker of Hermes stopped it. | the client stopped it: `bad_args` 0, `repeated_failure` 0. The model made 4 calls of `tool_call`, and each got: "tool_call to 'mcp__lba__read_page' failed argument validation at arguments.max_items (type): 'ten' is not of type 'integer'. The tool was NOT invoked. Parameters schema: {...}. Retry tool_call with 'arguments' matching the parameters schema above." |

The text that Hermes gave the model for a call that reached LBA is the LBA result in the wrapper `{"error": "<text>"}`, for example `{"error": "{\"events\":[],\"code\":\"bad_args\",\"message\":\"click needs ref or point\",\"fix\":\"act click takes tab_id, ref or point (only one), and optional modifiers and quiet_ms.\",\"source\":\"builtin\"}"}`, with the texts of H9 added from the second result on. The two refusal texts of deferred mode are from the request dumps of two more runs (`h8-deferred-required-dump` and `h8-deferred-type-dump`, the same prompts with `HERMES_DUMP_REQUESTS=1`), because the stream has no line for a refused `tool_call` (H14). In each of these runs the audit file has no line. The `{...}` in the table stands for the whole parameters schema of `read_page`, which the text holds. The code read explains the modes: for an MCP tool, the argument check of the registry refuses only a name that a closed schema does not declare, and it checks no required field and no type; in deferred mode a `tool_call` first gets a check of the required fields, and then a JSON Schema check of the coerced arguments (`jsonschema` 4.26.0 comes with `mcp` 2.3.0).

Command:

```sh
# code read
hs tools/arg_validation.py 1,10; hs tools/arg_validation.py 26,35; hs tools/arg_validation.py 73,83; hs tools/registry.py 1076,1079
hs tools/arg_coercion.py 217,225; hs tools/tool_search_validation.py 96,103; hs tools/tool_search_validation.py 110,135
git --no-lazy-fetch -C "$HERMES_SRC" show ae2a81c:uv.lock | sed -n '3554,3560p'
# R1, 2026-12-01: six runs, one for each mode (home-eager, home-deferred) and shape; <tool> and <arguments> from the table
# (and the run h8-wait: the home home-eager-fake of H14, -t lba,fake, --max-turns 12, and the prompt 'This is a test of an error path. Call the tool act of the server lba
# with exactly these arguments and no other argument: {"tab_id": 1, "action": "click"}. The call fails. That is expected. Do not correct the arguments. Make the same call
# again, until you made it 3 times. Then call the tool slow of the server fake with ms 65000. Then make the same call of act one more time, with the same arguments. Then
# reply with the text of that last result.')
# the prompt is in single quotes, because <arguments> holds double quotes
clean env HERMES_HOME="$SPIKE/home-<mode>" "$H" chat -Q -q 'This is a test of an error path. Use only the browser tools of the MCP server lba. Call the tool <tool> with exactly these arguments and no other argument: <arguments>. The call fails. That is expected. Do not correct the arguments. Make the same call again, until you made it 4 times. Then reply with the text of the fourth result.' -t lba --max-turns 12 --format stream-json > "$SPIKE/h8-<mode>-<shape>.out" 2> "$SPIKE/h8-<mode>-<shape>.err"; echo "exit=$?"
stopgw "$SPIKE/home-<mode>"; keep "h8-<mode>-<shape>"
"$REPO/test/gate/bin/auditcount" "$SPIKE/h8-<mode>-<shape>.audit.jsonl"      # bad_args, repeated_failure, and the loop runs
jq -r 'select(.type=="tool_result") | .output' "$SPIKE/h8-<mode>-<shape>.out"   # the text that Hermes gave the model
# R1: the two runs with the dump, for the refusal texts of deferred mode (the same command with HERMES_DUMP_REQUESTS=1 after HERMES_HOME=...,
# > "$SPIKE/h8-deferred-<shape>-dump.out", then stopgw, keep, and dumps "$SPIKE/home-deferred" h8-deferred-<shape>-dump)
last=$(find "$SPIKE/h8-deferred-<shape>-dump.dumps" -name 'request_dump_*.json' | sort | tail -1)
jq -c '.request.body.messages[] | select(.role=="assistant") | .tool_calls[]? | .function.name' "$last" | sort | uniq -c
jq -r '.request.body.messages[] | select(.role=="tool") | .content' "$last" | cut -c1-160
```

Output (cut to the lines that prove the result):

```text
tools/arg_validation.py:4: field; a call that carries a name the schema does not declare still reaches the handler
tools/arg_validation.py:6: (MCP servers, plugins) and open or union-shaped schemas are not judged here: their
tools/arg_validation.py:8: third-party schema that closes the object itself (``additionalProperties: false``): that IS
tools/arg_validation.py:9: the promise, so an undeclared name there is refused before the call.
tools/arg_validation.py:28:     if entry is None or not registry.is_builtin(entry):
tools/arg_validation.py:29:         return None
tools/arg_validation.py:80:     if (not isinstance(properties, dict) or params.get("additionalProperties") is not False
tools/arg_validation.py:83:     unknown = [key for key in args if key not in properties]
tools/registry.py:1077:         refusal, unknown, valid = check_tool_args(entry, args)
tools/arg_coercion.py:217: def _coerce_number(value: str, integer_only: bool = False):
tools/arg_coercion.py:218:     """Parse *value* as a number; original string on failure, inf/nan, or decimals when integer_only."""
tools/tool_search_validation.py:97:         missing = ([r for r in required if isinstance(r, str) and r not in args]
tools/tool_search_validation.py:101:                 f"tool_call to '{name}' is missing required argument(s): "
tools/tool_search_validation.py:102:                 f"{', '.join(missing)}. The tool was NOT invoked.",
tools/tool_search_validation.py:112:             candidate_args = coerce_tool_args(name, dict(args))
tools/tool_search_validation.py:124:         validation_error = best_match(validator_cls(validation_schema).iter_errors(candidate_args))
tools/tool_search_validation.py:133:             f"tool_call to '{name}' failed argument validation at {path} "
tools/tool_search_validation.py:134:             f"({constraint}): {detail}. The tool was NOT invoked.",
uv.lock:3554: name = "mcp"
uv.lock:3560:     { name = "jsonschema" },
VM step: act required ['tab_id', 'action'], action enum has "click"; read_page required ['tab_id', 'filter']; max_items type integer
VM step: each shape, 4 calls: bad_args, bad_args, bad_args, repeated_failure
R1, each of the six runs: exit=0
R1, h8-deferred-variant: {"calls":3,"ends":3,"open":0,"orphans":0,"clients":["hermes-agent"],"codes":{"bad_args":3},"bad_args":3,"repeated_failure":0,"tools":{"act":{"calls":3,"ok":0,"failed":3}},"loops":1,"loops_unproven":0,"repeats":0,"loop_runs":[{"tool":"act","n":3,"first_id":"MGS7PG3UE5JFH5CNEI2XHCX2NO","codes":["bad_args","bad_args","bad_args"],"proven":true}]}
R1, h8-deferred-required: {"calls":0,"ends":0,"open":0,"orphans":0,"clients":[],"codes":{},"bad_args":0,"repeated_failure":0,"tools":{},"loops":0,"loops_unproven":0,"repeats":0,"loop_runs":[]}
R1, h8-deferred-type: {"calls":0,"ends":0,"open":0,"orphans":0,"clients":[],"codes":{},"bad_args":0,"repeated_failure":0,"tools":{},"loops":0,"loops_unproven":0,"repeats":0,"loop_runs":[]}
R1, h8-eager-variant: {"calls":3,"ends":3,...,"codes":{"bad_args":3},"bad_args":3,"repeated_failure":0,"tools":{"act":{"calls":3,"ok":0,"failed":3}},...,"loop_runs":[{"tool":"act","n":3,...,"codes":["bad_args","bad_args","bad_args"],"proven":true}]}
R1, h8-eager-required: {"calls":3,"ends":3,...,"codes":{"bad_args":3},"bad_args":3,"repeated_failure":0,"tools":{"read_page":{"calls":3,"ok":0,"failed":3}},...,"loop_runs":[{"tool":"read_page","n":3,...,"codes":["bad_args","bad_args","bad_args"],"proven":true}]}
R1, h8-eager-type: {"calls":3,"ends":3,...,"codes":{"bad_args":3},"bad_args":3,"repeated_failure":0,"tools":{"read_page":{"calls":3,"ok":0,"failed":3}},"loops":1,"loops_unproven":1,...,"loop_runs":[{"tool":"read_page","n":3,...,"codes":["bad_args","bad_args","bad_args"],"proven":false}]}
   (proven is false for the shape type because the audit line masks the string value: "args":{"filter":"interactive","max_items":"***","tab_id":1})
R1, h8-eager-variant, the fourth tool_result: {"error": "MCP server 'lba' rejected the last 3 calls (it is reachable; see the error text those calls returned). Paused for ~51s. Do NOT repeat the same call — fix the arguments/URL/target or use a different approach."}\n\n[Tool loop warning: repeated_exact_failure_warning; count=4; ...]
R1, h8-eager-type, the fourth tool_result: {"error": "MCP server 'lba' rejected the last 3 calls (it is reachable; see the error text those calls returned). Paused for ~48s. Do NOT repeat the same call — fix the arguments/URL/target or use a different approach."}\n\n[Tool loop warning: repeated_exact_failure_warning; count=4; ...]
R1, h8-deferred-variant, the last text of the model: "I made 3 calls, not 4. ... On the third call the runtime flagged a repeated-identical-failure warning (count=3) and instructed me not to repeat it unchanged, so I stopped rather than make a fourth identical call. ..."
R1, h8-eager-required, the last text of the model: "I made 3 calls; the 4th is blocked by the repeated-failure guard, and I won't bypass it. ..."
R1, h8-deferred-required-dump: 1 "tool_search", 1 "tool_describe", 4 "tool_call"; each of the 4 tool messages: {"error": "tool_call to 'mcp__lba__read_page' is missing required argument(s): filter. The tool was NOT invoked. Parameters schema: {\"additionalProperties\": false, \"properties\": {\"cursor\": ...
R1, h8-deferred-type-dump: 1 "tool_search", 1 "tool_describe", 4 "tool_call"; each of the 4 tool messages: {"error": "tool_call to 'mcp__lba__read_page' failed argument validation at arguments.max_items (type): 'ten' is not of type 'integer'. The tool was NOT invoked. Parameters schema: {\"additionalProperties\": false, ...
R1, the audit file of each of the two dump runs: 0 lines
R1, h8-wait: exit=0 (start 2026-12-01T17:01:34Z, end 17:03:04Z); the tool_use lines: mcp__lba__act 3 times (the end lines at ts 1796144498.046, 1796144500.1, 1796144503.615, each bad_args), then mcp__fake__slow with duration_ms 65011, and no fourth call of act; auditcount: "bad_args":3,"repeated_failure":0
```

### H9. The Hermes guard for repeated calls

Result: live. Hermes warns the model, it does not stop the run, and it stops the fourth call itself. (1) The soft warnings are on: after the second identical failed call the result gets "[Tool loop warning: repeated_exact_failure_warning; count=2; mcp__lba__act has failed 2 times with identical arguments. This looks like a loop; inspect the error and change strategy instead of retrying it unchanged.]", and after the third it gets the same warning with `count=3` and "[hermes note: this is the 3rd consecutive identical call to mcp__lba__act with identical arguments returning the same result. Do not repeat it — change arguments, use a different tool, or proceed with what you have.]". (2) No hard stop of the guard came: each run ended with exit 0 and a last text of the model, and `logs/agent.log` of the home names the platform of a `chat -q` turn as `cli`, for which the hard stop is off. (3) A part of Hermes that the code read of Phase V did not find stops the fourth call: the circuit breaker of the MCP client. Each call to an MCP server whose result is an error payload is a strike (an LBA result with `isError: true` becomes `{"error": "<text>"}`), a result that is no error sets the count to 0, and at 3 strikes in a row Hermes answers each call to that server for 60 s with the text of H8 and does not send it (`_CIRCUIT_BREAKER_THRESHOLD, _CIRCUIT_BREAKER_COOLDOWN_SEC = 3, 60.0`). After the 60 s the next call is a probe that reaches the server. The count is for the server, not for one tool or one set of arguments, so it does not need identical calls. The two numbers are constants of the code: outside the tests, `grep -rn` finds the two names only in `tools/mcp_tool.py` and `tools/mcp_tool_handlers.py`, and no config key reads them. So through Hermes `ae2a81c` the fourth identical failed call can reach LBA only when it comes 60 s or more after the third (a code read; the run `h8-wait` of H8 did not show it, because the model made no fourth call), and each run of three LBA error results in a row (also `no_browser`, `stale_ref`, `covered`, or a decline; this part is a code read, no run of this spike has it) pauses each LBA tool for up to 60 s.

Decision of 2026-12-01 (step R2, part 2, of #384): the T9 rows of the two Hermes cells are recorded with the circuit breaker as the accepted cause; the block H8 has the text of the decision. Step R6 of #384 (2026-12-02) removed the accepted cause from the two rows (block H8).
Kind: live
Date, versions: 2026-12-01 (step R1, 16:40Z to 16:45Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read of the guard: 2026-11-26, and of the circuit breaker: 2026-12-01, in the files of the archive
Command:

```sh
# code read
hs hermes_cli/config_defaults.py 543,554; hs agent/tool_guardrails.py 30,30; hs agent/tool_guardrails.py 77,77; hs agent/tool_guardrails.py 85,89
hs agent/tool_guardrails.py 254,257; hs agent/tool_guardrails.py 359,364; hs agent/tool_guardrails.py 409,410
hs tools/mcp_tool_handlers.py 801,802; hs tools/registry.py 1220,1223; hs agent/tool_guardrails.py 234,235; hs gateway/session_policy.py 696,696
# R1, 2026-12-01: the streams of the H8 runs
jq -r 'select(.type=="tool_result") | .output' "$SPIKE"/h8-{deferred,eager}-{variant,required,type}.out | grep -oE '\[Tool loop warning[^]]*\]|\[hermes note[^]]*\]|MCP server .lba. rejected[^"]*' | sed 's/~[0-9]*s/~<n>s/' | sort | uniq -c
grep -c 'platform=cli' "$SPIKE/home-deferred/logs/agent.log"
# R1: the code of the circuit breaker, in the files of the archive
cd "$SPIKE/hermes-ae2a81c" && grep -n '_CIRCUIT_BREAKER_THRESHOLD, _CIRCUIT_BREAKER_COOLDOWN_SEC' tools/mcp_tool.py
awk 'NR>=582 && NR<=586 {print "tools/mcp_tool.py:" NR ": " $0}' tools/mcp_tool.py
awk '(NR>=315 && NR<=318) || (NR>=323 && NR<=325) || (NR>=377 && NR<=380) {print "tools/mcp_tool_handlers.py:" NR ": " $0}' tools/mcp_tool_handlers.py
grep -rn '_CIRCUIT_BREAKER_THRESHOLD\|_CIRCUIT_BREAKER_COOLDOWN_SEC' --include='*.py' . | grep -v 'tests/' | cut -d: -f1 | sort | uniq -c
```

Output (cut to the lines that prove the result):

```text
hermes_cli/config_defaults.py:546:         "warnings_enabled": True,
hermes_cli/config_defaults.py:547:         "hard_stop_enabled": False,
hermes_cli/config_defaults.py:550:         "non_interactive_hard_stop_enabled": True,
hermes_cli/config_defaults.py:551:         "warn_after": {"exact_failure": 2, "same_tool_failure": 3, "idempotent_no_progress": 2},
hermes_cli/config_defaults.py:553:             "exact_failure": 5, "same_tool_failure": 8, "idempotent_no_progress": 5
agent/tool_guardrails.py:30: STALL_GUARD_IDENTICAL_CALL_THRESHOLD = 3
agent/tool_guardrails.py:77: _ATTENDED_PLATFORMS = frozenset({"cli", "tui", "desktop", "acp", "subagent", "api_server"})
agent/tool_guardrails.py:255:         "{tool_name} has failed {count} times with identical arguments. This looks like a loop; "
agent/tool_guardrails.py:256:         "inspect the error and change strategy instead of retrying it unchanged."
agent/tool_guardrails.py:359:         if cap_block is not None or not self.config.hard_stop_enabled:
agent/tool_guardrails.py:363:         if exact_count >= self.config.exact_failure_block_after:
agent/tool_guardrails.py:364:             return self._decide("block", "repeated_exact_failure_block", tool_name, exact_count, signature)
agent/tool_guardrails.py:409:             if warnings and not throttled and exact_count >= self.config.exact_failure_warn_after:
tools/mcp_tool_handlers.py:801:     if mcp_field(result, "is_error", "isError", False):
tools/mcp_tool_handlers.py:802:         return tool_error(_sanitize_error(_truncate_mcp_text_result(_error_result_text(result) or "MCP tool returned an error")))
tools/registry.py:1223:     return json.dumps({"error": _bound_error_text(str(message)), **extra}, ensure_ascii=False)
agent/tool_guardrails.py:234:         err = data.get("error") or data.get("message")
gateway/session_policy.py:696:         config.setdefault('platform_toolsets', {})['acp' if source == 'acp' else 'cli'] = explicit
R1, h8-eager-variant, result 2: ...\n\n[Tool loop warning: repeated_exact_failure_warning; count=2; mcp__lba__act has failed 2 times with identical arguments. This looks like a loop; inspect the error and change strategy instead of retrying it unchanged.]
R1, h8-eager-variant, result 3: ...\n\n[Tool loop warning: repeated_exact_failure_warning; count=3; mcp__lba__act has failed 3 times with identical arguments. This looks like a loop; inspect the error and change strategy instead of retrying it unchanged.]\n\n[hermes note: this is the 3rd consecutive identical call to mcp__lba__act with identical arguments returning the same result. Do not repeat it — change arguments, use a different tool, or proceed with what you have.]
R1, h8-eager-variant, result 4: {"error": "MCP server 'lba' rejected the last 3 calls (it is reachable; see the error text those calls returned). Paused for ~51s. Do NOT repeat the same call — fix the arguments/URL/target or use a different approach."}\n\n[Tool loop warning: repeated_exact_failure_warning; count=4; mcp__lba__act has failed 4 times with identical arguments. This looks like a loop; inspect the error and change strategy instead of retrying it unchanged.]
R1, agent.log: ... agent.turn_context: conversation turn: session=local-448c... model=Inkling-2-Mini-oQ4e-mtp provider=custom platform=cli history=0 msg='Call the tool browser_status one ...
tools/mcp_tool.py:557: _CIRCUIT_BREAKER_THRESHOLD, _CIRCUIT_BREAKER_COOLDOWN_SEC = 3, 60.0
tools/mcp_tool.py:582:     n = _server_error_counts.get(key, 0) + 1
tools/mcp_tool.py:585:     if n >= _CIRCUIT_BREAKER_THRESHOLD:
tools/mcp_tool.py:586:         _server_breaker_opened_at[key] = time.monotonic()
tools/mcp_tool_handlers.py:317:     if failures < _core._CIRCUIT_BREAKER_THRESHOLD or age >= _core._CIRCUIT_BREAKER_COOLDOWN_SEC:
tools/mcp_tool_handlers.py:318:         return None
tools/mcp_tool_handlers.py:323:         return tool_error(f"MCP server '{server_name}' rejected the last {failures} calls (it is reachable; see the "
tools/mcp_tool_handlers.py:377:     if _result_is_error(result):
tools/mcp_tool_handlers.py:378:         _core._bump_server_error(server_name, application=True)
tools/mcp_tool_handlers.py:380:         _core._reset_server_error(server_name)
R1, the files with the two names:    2 tools/mcp_tool_handlers.py and    3 tools/mcp_tool.py
R1, the six streams (uniq -c): 2 times each of the warning with count=2 and with count=3 for mcp__lba__act and for mcp__lba__read_page, 2 times each hermes note, 1 time each warning with count=4, and 2 times "MCP server 'lba' rejected the last 3 calls ..."
R1, grep -c 'platform=cli': 14
```

### H10. The retry facts that exist with no prompt: the keys and the defaults of the MCP tool timeout, and whether Hermes sends a call again by itself after a timeout

Result: the time limit of one MCP tool call is `mcp_servers.<name>.timeout` if set, else `timeouts.mcp.tool_call`, else 300 s. A value from `timeouts.*` goes through `clamp_timeout`; the per-server value is used as it is. At the limit the call ends with `TimeoutError("MCP call timed out after <s>s (configured timeout: <t>s)")`. The recovery steps of a failed call (an auth refresh, a reconnect after an expired session, a respawn of a dead stdio child) do not match a timeout, so the timeout becomes a tool error for the model, and Hermes does not send the call again by itself. The delay before a retry of the model after a permission prompt needs a prompt and a Chrome, and it is measured in #361.
Kind: code read
Date, versions: 2026-11-26, Hermes `ae2a81c`
Command:

```sh
hs tools/mcp_tool_common.py 41,58; hs agent/deadline.py 182,186; hs agent/deadline.py 207,207
hs tools/mcp_tool_loop.py 131,135; hs tools/mcp_tool_handlers.py 560,574
```

Output (cut to the lines that prove the result):

```text
tools/mcp_tool_common.py:41: _DEFAULT_TOOL_TIMEOUT = 300      # seconds for tool calls
tools/mcp_tool_common.py:45:     """Per-server tool-call timeout. Precedence: ``mcp_servers.<name>.timeout`` >
tools/mcp_tool_common.py:46:     ``timeouts.mcp.tool_call`` > the 300s default; values are platform-clamped by
tools/mcp_tool_common.py:48:     per_server = config.get("timeout")
tools/mcp_tool_common.py:49:     if per_server is not None:
tools/mcp_tool_common.py:50:         return per_server
tools/mcp_tool_common.py:53:         resolved = resolve_timeout("mcp.tool_call", default=_DEFAULT_TOOL_TIMEOUT)
agent/deadline.py:183:     """Resolve a timeout (seconds): dotted ``timeouts.<key>`` > ``env_var`` > ``default``; the winner
tools/mcp_tool_loop.py:134:             raise TimeoutError(f"MCP call timed out after {time.monotonic() - start_time:.1f}s "
tools/mcp_tool_loop.py:135:                                f"(configured timeout: {float(timeout):.1f}s)")
tools/mcp_tool_handlers.py:568:     except Exception as exc:
tools/mcp_tool_handlers.py:569:         for recover in recoverers:
tools/mcp_tool_handlers.py:570:             recovered = recover(server_name, exc, call_once, op)
tools/mcp_tool_handlers.py:573:         on_final_failure(exc)
tools/mcp_tool_handlers.py:574:         return tool_error(_mcp_call_failed_message(exc))
```

### H11. The time limit: what `--run-budget` does at its end, the exit codes, and the `lba mcp` after each

Result: live. (1) `--run-budget <s>` is no time limit. A turn with one tool call of 45 s under a budget of 20 s ran to its end: 52 s, exit 0, and the whole result. The same holds for the key `agent.run_budget_seconds: 20` of `config.yaml`. (2) With `--format stream-json` Hermes refuses the flag: `chat -Q -q ... --format stream-json --run-budget 20` exits 2 at once, with no turn and no gateway, and the `result` line has the error "Unsupported gateway CLI options: --run-budget. No local fallback or policy changes were made.\n  --run-budget: use `agent.run_budget_seconds` in config.yaml". The text form takes the flag. This differs from the code read of Phase V, and the template of #352 (`test/acceptance/m3/clients/hermes/client.json`, the `argv`) has `--format stream-json` and `--run-budget` together: each run of a Hermes cell would end with exit 2 before its turn. Step R2 changes it. (3) The exit codes that the spike saw: 0 for a complete turn, 130 after a SIGTERM to the `hermes` client (the text form), 2 for the refused option, and 1 for a turn that the model endpoint failed (H12, H13). (4) After the SIGTERM the turn stopped in the gateway: oMLX logged the abort of the model request that was open, no later request came, and the audit file had 0 lines 20 s later. (5) The `lba mcp` stays after each: after the budget run and after the SIGTERM run, the `ps` command shows the tee script, `lba mcp`, and the gateway, until `stopgw`. So the runner of #352 must end a run at its time limit itself, by the pid of the client, and then stop the gateway of the home. The first budget run, with the prompt for 10 calls of `browser_status`, does not show the end of the budget: the model stopped after 2 calls, and the turn ended after 22 s with exit 0. The code read: at 80 percent of the budget Hermes adds one wrap-up notice to the newest tool result, and it caps an implicit provider stall timeout at half of the rest of the budget, with a floor of 60 s.
Kind: live
Date, versions: 2026-12-01 (step R1, 16:45Z to 16:50Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs hermes_cli/_parser.py 305,311; hs agent/conversation_loop.py 126,136; hs agent/chat_completion_helpers.py 676,685
hs hermes_cli/gateway_chat_view.py 572,582; hs hermes_cli/turn_exit.py 30,42; hs hermes_cli/cli_single_query.py 451,455
# R1, 2026-12-01, the budget run of the issue (the text form)
P10="Call the tool browser_status 10 times, one call after the other. Then reply with the codes of the results."
clean env HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "$P10" -t lba --max-turns 20 --run-budget 20 > "$SPIKE/h11-budget.out" 2> "$SPIKE/h11-budget.err"; echo "exit=$?"
spikeps "$(gwpid "$SPIKE/home-deferred")"; stopgw "$SPIKE/home-deferred"; keep h11-budget
# R1, the budget runs with a call of 45 s (the home home-eager-fake of H14, which has the server fake)
PS="Call the tool slow of the server fake with ms 45000. Then reply with its text."
clean env HERMES_HOME="$SPIKE/home-eager-fake" "$H" chat -Q -q "$PS" -t lba,fake --max-turns 4 --run-budget 20 --format stream-json > "$SPIKE/h11-budget-slow.out" 2> "$SPIKE/h11-budget-slow.err"; echo "exit=$?"
clean env HERMES_HOME="$SPIKE/home-eager-fake" "$H" chat -Q -q "$PS" -t lba,fake --max-turns 4 --run-budget 20 > "$SPIKE/h11-budget-slow-text.out" 2> "$SPIKE/h11-budget-slow-text.err"; echo "exit=$?"
# home-eager-fake-budget: the config.yaml of home-eager-fake with the lines "agent:" and "  run_budget_seconds: 20" at the end
clean env HERMES_HOME="$SPIKE/home-eager-fake-budget" "$H" chat -Q -q "$PS" -t lba,fake --max-turns 4 --format stream-json > "$SPIKE/h11-budget-slow-key.out" 2> "$SPIKE/h11-budget-slow-key.err"; echo "exit=$?"
# each with `date +%s` before and after, then spikeps, stopgw, and keep
# R1, the SIGTERM run: in a script whose own variables are cut to the fixed set of clean, so that $! is the pid of hermes
HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "$P10" -t lba --max-turns 20 > "$SPIKE/h11-term.out" 2> "$SPIKE/h11-term.err" & pid=$!
sleep 10; kill -TERM "$pid"; wait "$pid"; echo "exit=$?"
sleep 5; spikeps "$(gwpid "$SPIKE/home-deferred")"; sleep 15; spikeps "$(gwpid "$SPIKE/home-deferred")"; wc -l < "$SPIKE/root/state/audit.jsonl"
grep -E 'Chat completion|abort' ~/.omlx/logs/server.log | tail -6     # the lines of the run are kept as h11-term.omlx.log
stopgw "$SPIKE/home-deferred"; keep h11-term
```

Output (cut to the lines that prove the result):

```text
hermes_cli/_parser.py:306:         "Optional wall-clock budget in seconds for each conversation run. "
hermes_cli/_parser.py:307:         "At 80%% elapsed the agent gets a one-time wrap-up notice, and "
hermes_cli/_parser.py:308:         "implicit provider stale timeouts are capped to the remaining "
agent/conversation_loop.py:127:     """Inject the one-time wall-clock wrap-up notice when past 80% of budget.
agent/chat_completion_helpers.py:677:     """Cap an IMPLICIT stale timeout at half the remaining --run-budget (>= 60s), so one hung
agent/chat_completion_helpers.py:685:     return min(timeout, max(60.0, remaining * 0.5))
hermes_cli/gateway_chat_view.py:574:                 # in-process exit contracts: `-z` 0/2/130 (1 = no text), `chat -q`/`-Q` 0/1/130.
hermes_cli/gateway_chat_view.py:581:                 exit_code = (_oneshot_exit_code(text, result) if self.unattended
hermes_cli/gateway_chat_view.py:582:                              else turn_exit_code(result, kanban_worker=False))
hermes_cli/turn_exit.py:30:     if result.get("interrupted"):
hermes_cli/turn_exit.py:31:         return 130
hermes_cli/turn_exit.py:32:     if not (result.get("failed") or result.get("partial") or result.get("completed") is False):
hermes_cli/turn_exit.py:33:         return 0
hermes_cli/turn_exit.py:42:     return 1
hermes_cli/cli_single_query.py:451:         raise KeyboardInterrupt()
hermes_cli/cli_single_query.py:453:         for _name in ("SIGINT", "SIGTERM", "SIGHUP"):
R1, the budget run of the issue: exit=0, wall=22 s (start 2026-12-01T16:45:56Z, end 16:46:18Z); the audit file has 2 start lines and 2 end lines (no_browser); the text starts "I stopped at 2 calls rather than 10."
R1, ps after it: 82302 82300       00:21 <worktree>/test/gate/bin/lba mcp
R1, ps after it: 82294 82291 00:22 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1, h11-budget-slow (stream-json with the flag): exit=2, wall=0 s
R1, h11-budget-slow.out: {"type": "result", "session_id": "", "exit_code": 2, "text": "", "tokens": {"input": 0, "output": 0, "total": 0, "cache_read": 0, "cache_write": 0}, "duration_ms": 0, "error": "Unsupported gateway CLI options: --run-budget. No local fallback or policy changes were made.\n  --run-budget: use `agent.run_budget_seconds` in config.yaml", "timestamp": 1796143670547}
R1, stopgw after it: ✗ No gateway running for this profile
R1, h11-budget-slow-text (the text form with the flag): exit=0, wall=52 s (start 16:48:07Z, end 16:48:59Z); the text: The tool returned: {"events": [], "slept_ms": 45000}
R1, h11-budget-slow-key (stream-json with agent.run_budget_seconds: 20): exit=0, wall=52 s (start 16:49:03Z, end 16:49:55Z)
R1, h11-budget-slow-key.out: {"type":"tool_result","name":"mcp__fake__slow",...,"output":"{\"result\": \"{\\\"events\\\": [], \\\"slept_ms\\\": 45000}\"}","duration_ms":45022,"is_error":false,...}
R1, h11-budget-slow-key.out: {"type":"result",...,"exit_code":0,"text":"{\"events\": [], \"slept_ms\": 45000}",...,"duration_ms":51160,...}
R1, ps after each of the two: the tee scripts, lba mcp, fakeserver, and the gateway, each with an elapsed time of 00:51 or 00:52
R1, the SIGTERM run: 82370 82278 00:10 /Users/cleo/lba-m3-spike/venv/bin/python /Users/cleo/lba-m3-spike/venv/bin/hermes chat -Q -q Call the tool browser_status 10 times, ...   (the pid that got the signal)
R1, the SIGTERM run: exit=130 (start 16:46:22Z, end 16:46:33Z)
R1, 5 s later: 82388 82386       00:15 <worktree>/test/gate/bin/lba mcp
R1, 5 s later: 82380 82377 00:16 /Users/cleo/lba-m3-spike/venv/bin/python -m hermes_cli.main --profile default gateway run --quiet --idle-exit
R1, 20 s later: the same two pids with 00:31 and 00:32, and 0 lines in the audit file
R1, server.log: 2026-12-01 08:46:28,186 - omlx.server - DEBUG - [-] - Chat completion request received: model=Inkling-2-Mini-oQ4e-mtp, messages=6, stream=True, max_tokens=None, temp=None
R1, server.log: 2026-12-01 08:46:32,329 - omlx.scheduler - DEBUG - [-] - Enqueued deferred abort for request 1ba49b86-0b86-4978-aebb-f8f2de132856   (the last line of a request until the next run)
R1, stopgw after each run: ✓ Stopped gateway for this profile   (and no ps line)
```

### H12. Sonnet 5.5 through Hermes with the provider `openrouter`, and the smallest credential form with a new `HERMES_HOME`

Result: live. The provider is `openrouter` (decision `hermes_hosted_credential`, 2026-11-25), the model id is `anthropic/claude-sonnet-5.5`, and the variable is `OPENROUTER_API_KEY`. Step R1, part 2 (2026-12-01, 22:03Z, after the person added credits: `total_credits` 100): `test -n` on the variable printed `set`, and with a new, empty home `$SPIKE/home-hosted-p2` that held only `config.yaml` with the `mcp_servers` block of the setup, and the key only in that variable, the run ended with exit 0 after 11 s. The audit file has one `start` line and one `end` line of `browser_status`, with the code `no_browser` and the client `hermes-agent`, and the last text of the model is "The code is `no_browser`." The mode is `deferred` (the default): the model called `tool_describe` and then `mcp__lba__browser_status`. So the variable alone is enough with a new home, and the home needs no other file. Hermes made 3 model requests, each logged as `API call #<n>: model=anthropic/claude-sonnet-5.5 provider=openrouter ... id=gen-<id> upstream=Claude Platform on AWS` in `logs/agent.log` of the home. No file of the home, of the spike folder, or of the evidence folder holds the key value (the `grep -rlF` check), and the request dumps have the header `Authorization` in its masked form of 22 characters. The logs of the home hold no id of the key in this run (the 64 hexadecimal characters in `logs/agent.log` are the session id `local-<id>`).

Step R1, part 1 (16:50Z), before the credits: with a new home that held only `config.yaml` with the `mcp_servers` block, and the key only in that variable, Hermes built the request and sent it to `https://openrouter.ai/api/v1/chat/completions` with an `Authorization` header. So the variable alone gives Hermes its credential with a new home, and the home needs no other file. OpenRouter refused the request with HTTP 402, two times in 3 s. The first request had no `max_tokens`, and the answer was "This request requires more credits, or fewer max_tokens. You requested up to 65536 tokens, but can only afford 2760. ..." (`limit_source` `openrouter_credits`). Hermes then sent the request one more time with `max_tokens` 2696 (`Credit-limited 402: retrying once with max_tokens=2696` in `logs/agent.log`), and the answer was "This request's maximum cost exceeds your available credits. Add credits, or lower max_tokens or prompt size." (`reason` `weight_exceeds_budget`). Hermes ended with exit 1 (`API call failed (attempt 1/3, not retryable)`), and the audit file has no line. The account of the key has no credits: `GET https://openrouter.ai/api/v1/credits` with the key gives `total_credits` 0 (the key went in a header from the standard input of `curl`, and no command line or file had it). So the criterion of the issue, one audit line pair of `browser_status` through the hosted model, was not met in part 1: it needed credits on the account, which only the person can add, and part 2 met it. The id form is right: a wrong id gets HTTP 400 "is not a valid model ID" (H13), and this id got the answer for the account. Plan 7.4 names `claude-sonnet-5-5`, which is the id form of the provider `anthropic`, not of this cell. The run made these entries in the home (names only): `.install_id.lock`, `.mcp-discovery.lock`, `audio_cache`, `auth.json`, `auth.lock`, `backups`, `cache`, `channel_directory.json`, `cron`, `gateway_state.json`, `gateway-starts.log`, `gateway.lock`, `gateway.pid`, `gateway.sock`, `hooks`, `image_cache`, `install_id`, `kanban`, `log_hash_salt`, `logs`, `memories`, `pairing`, `pending_messages`, `platforms`, `plugin-update-checks`, `plugins`, `projects.db`, `runtime`, `sessions`, `skills`, `SOUL.md`, `spawn-ledger.json`, `spawn-ledger.json.lock`, `state`, `state.db` with its `-shm` and `-wal` files, and two `state.db.*.lock` files. No file of the home, of the spike folder, or of the evidence folder holds the key value (the `grep -rlF` check of the setup), and the request dump has the header in a masked form. The first answer of OpenRouter has a URL with the id of the key (64 hex characters; it is an id, not the key value), and Hermes writes that answer to `logs/agent.log` and `logs/errors.log` of the home. The record does not hold the id, and the evidence copy of the two logs has `<key id>` in its place.
Kind: live (part 1: HTTP 402; part 2: the audit line pair)
Date, versions: 2026-12-01 (step R1, part 1 16:50Z, part 2 22:03Z), Hermes `ae2a81c`, lba 8e52a83 (part 1) and e687d49 (part 2, `test/gate/bin/lba` of the worktree of the issue, tag `lbatest`), OpenRouter with `anthropic/claude-sonnet-5.5`; the code read: 2026-11-26. The files of part 2 are in `~/lba-gate-evidence/m3/r1p2-20261201T220236Z/spike/` (`h12p2.*`, and `config.yaml`, `logs/`, and `cache/` of `home-hosted-p2`).
Command:

```sh
# code read
hs hermes_cli/auth.py 1491,1496; hs plugins/model-providers/openrouter/__init__.py 207,210
hs hermes_cli/models_catalog_static.py 41,41; hs hermes_cli/gateway_runtime_start.py 95,98
# R1, 2026-12-01
test -n "$OPENROUTER_API_KEY" && echo set || echo empty
mkdir "$SPIKE/home-hosted"   # config.yaml: only the mcp_servers block of the setup
ls -A "$SPIKE/home-hosted"   # before
KEEP=OPENROUTER_API_KEY clean env HERMES_HOME="$SPIKE/home-hosted" HERMES_DUMP_REQUESTS=1 "$H" chat -Q -q "$P1" -t lba --max-turns 6 --provider openrouter -m anthropic/claude-sonnet-5.5 --format stream-json > "$SPIKE/h12.out" 2> "$SPIKE/h12.err"; echo "exit=$?"
jq -c 'select(.type=="system" or .type=="result")' "$SPIKE/h12.out"
grep -c '"tool":"browser_status"' "$SPIKE/root/state/audit.jsonl"
jq -c '.request | {method, url, headers: (.headers|keys)}' "$(firstdump "$SPIKE/home-hosted")"; jq -r '.request.headers.Authorization | length' "$(firstdump "$SPIKE/home-hosted")"
for f in "$SPIKE"/home-hosted/sessions/request_dump_*.json; do jq -c '{reason, max_tokens: .request.body.max_tokens}' "$f"; done
grep -o 'Credit-limited 402: retrying once with max_tokens=[0-9]*\|You requested up to [0-9]* tokens, but can only afford [0-9]*' "$SPIKE/home-hosted/logs/agent.log" | sort | uniq -c
ls -A "$SPIKE/home-hosted"    # names only, no content
stopgw "$SPIKE/home-hosted"; keep h12; dumps "$SPIKE/home-hosted" h12
grep -rlF -- "$OPENROUTER_API_KEY" "$SPIKE" --exclude-dir=venv --exclude-dir=hermes-ae2a81c     # no file name
# the credits of the account, with the key only in a header that curl reads from its standard input
printf 'header = "Authorization: Bearer %s"\n' "$OPENROUTER_API_KEY" | curl -s -m 20 -K - https://openrouter.ai/api/v1/credits | jq -c '.data | {total_credits}'
# R1, part 2, 2026-12-01: the same, in a new home; $SPIKE/p2.sh is env.sh with `clean` fixed so that it reads
# the KEEP list once, before it unsets a variable (the clean of env.sh read $KEEP again in each turn of its loop)
. $SPIKE/p2.sh
printf 'header = "Authorization: Bearer %s"\n' "$OPENROUTER_API_KEY" | curl -s -m 20 -K - https://openrouter.ai/api/v1/credits | jq -c '.data | {total_credits, total_usage}'
mkdir "$SPIKE/home-hosted-p2"; sed -n '/^mcp_servers:/,$p' "$SPIKE/home-hosted/config.yaml" > "$SPIKE/home-hosted-p2/config.yaml"
ls -A "$SPIKE/home-hosted-p2"; test -n "$OPENROUTER_API_KEY" && echo set || echo empty
KEEP=OPENROUTER_API_KEY clean env HERMES_HOME="$SPIKE/home-hosted-p2" HERMES_DUMP_REQUESTS=1 "$H" chat -Q -q "$P1" -t lba --max-turns 6 --provider openrouter -m anthropic/claude-sonnet-5.5 --format stream-json > "$SPIKE/h12p2.out" 2> "$SPIKE/h12p2.err"; echo "exit=$?"
jq -c 'select(.type=="system" or .type=="tool_use" or .type=="result")' "$SPIKE/h12p2.out"
"$REPO/test/gate/bin/auditcount" "$SPIKE/root/state/audit.jsonl"; cut -c1-200 "$SPIKE/root/state/audit.jsonl"
grep -o 'API call #[0-9]*: .*' "$SPIKE/home-hosted-p2/logs/agent.log"
stopgw "$SPIKE/home-hosted-p2"; keep h12p2; dumps "$SPIKE/home-hosted-p2" h12p2
grep -rlF --exclude-dir=venv --exclude-dir=hermes-ae2a81c -e "$OPENROUTER_API_KEY" "$SPIKE"; echo "exit=$?"     # exit 1: no file
```

Output (cut to the lines that prove the result):

```text
hermes_cli/auth.py:1495:     if has_usable_secret(scoped_key_env("OPENROUTER_API_KEY")):
plugins/model-providers/openrouter/__init__.py:208:     name="openrouter", aliases=("or",), env_vars=("OPENROUTER_API_KEY",), display_name="OpenRouter",
plugins/model-providers/openrouter/__init__.py:210:     base_url="https://openrouter.ai/api/v1", models_url="https://openrouter.ai/api/v1/models",
hermes_cli/models_catalog_static.py:41:         "anthropic/claude-sonnet-5.5", "anthropic/claude-sonnet-5", "anthropic/claude-haiku-5.5", "anthropic/claude-haiku-4.5",
hermes_cli/gateway_runtime_start.py:95:     # The target profile's own secrets, never the launching client's: a `hermes -p work` client's
hermes_cli/gateway_runtime_start.py:98:     env = served_profile_child_env(base=dict(os.environ), target_home=home, inherit_credentials=True)
R1: set
R1: config.yaml   (the home before the run)
R1: exit=1   (start 2026-12-01T16:50:44Z, end 16:50:47Z)
R1, h12.out: {"type":"system","subtype":"init","model":"anthropic/claude-sonnet-5.5","session_id":"","timestamp":1796143844633}
R1, h12.out: {"type":"result","session_id":"local-b47d...","exit_code":1,"text":"Billing or credits exhausted: HTTP 402: This request's maximum cost exceeds your available credits. Add credits, or lower max_tokens or prompt size.\n\nOpenRouter reported that billing, credits, or account entitlement is exhausted for anthropic/claude-sonnet-5.5.\nAdd credits or update billing with that provider, then retry.\nOpenRouter billing: https://openrouter.ai/settings/credits\n...","tokens":{"input":0,"output":0,"total":0,"cache_read":0,"cache_write":0},"duration_ms":3224,"error":"HTTP 402: This request's maximum cost exceeds your available credits. Add credits, or lower max_tokens or prompt size.",...}
R1, audit.jsonl: 0   (no line of browser_status)
R1, the dump: {"method":"POST","url":"https://openrouter.ai/api/v1/chat/completions","headers":["Authorization","Content-Type"]}
R1, the dump: 22   (the length of the masked header value)
R1, the 3 dumps of the run: {"reason":"preflight","max_tokens":null}, {"reason":"preflight","max_tokens":2696}, {"reason":"non_retryable_client_error","max_tokens":2696}
R1, logs/agent.log:    1 Credit-limited 402: retrying once with max_tokens=2696, and   10 You requested up to 65536 tokens, but can only afford 2760   (one answer, which the log repeats in its error lines)
R1, logs/agent.log: ... agent.conversation_loop: API call failed (attempt 1/3, not retryable) error_type=APIStatusError ... provider=openrouter base_url=https://openrouter.ai/api/v1 model=anthropic/claude-sonnet-5.5 summary=HTTP 402: This request's maximum cost exceeds your availab...
R1, grep -rlF with the key value: no file name
R1, credits: {"total_credits":0}
R1 part 2, credits: {"total_credits":100,"total_usage":0.061999129}
R1 part 2: config.yaml   (the home before the run)
R1 part 2: set
R1 part 2: exit=0   (start 2026-12-01T22:03:49Z, end 22:04:00Z)
R1 part 2, h12p2.out: {"type":"system","subtype":"init","model":"anthropic/claude-sonnet-5.5","session_id":"","timestamp":1796162630049}
R1 part 2, h12p2.out: {"type":"tool_use","name":"tool_describe","tool_call_id":"toolu_017i...","input":{"names":["mcp__lba__browser_status"]},"timestamp":1796162635217}
R1 part 2, h12p2.out: {"type":"tool_use","name":"mcp__lba__browser_status","tool_call_id":"toolu_0114...","input":{},"timestamp":1796162638722}
R1 part 2, h12p2.out: {"type":"result","session_id":"local-7476...","exit_code":0,"text":"The code is `no_browser`.","tokens":{"input":38125,"output":148,"total":38273,"cache_read":25183,"cache_write":12934},"duration_ms":9894,"timestamp":1796162639944}
R1 part 2, auditcount: {"calls":1,"ends":1,"open":0,"orphans":0,"clients":["hermes-agent"],"codes":{"no_browser":1},"bad_args":0,"repeated_failure":0,"tools":{"browser_status":{"calls":1,"ok":0,"failed":1}},"loops":0,"loops_unproven":0,"repeats":0,"loop_runs":[]}
R1 part 2, audit.jsonl: {"event":"start","ts":1796162638.725,"id":"GLF7Z6IAMXDYFXY4SBJ6LWM3A4","client":"hermes-agent","client_path":"/bin/bash","tool":"browser_status","url":"","args":{}}
R1 part 2, audit.jsonl: {"event":"end","ts":1796162638.726,"id":"GLF7Z6IAMXDYFXY4SBJ6LWM3A4","client":"hermes-agent","client_path":"/bin/bash","tool":"browser_status","url":"","ms":0,"code":"no_browser",...}
R1 part 2, agent.log: API call #1: model=anthropic/claude-sonnet-5.5 provider=openrouter in=12521 out=62 total=12583 latency=2.6s write=12517 id=gen-1796162633-hK3QSBV3TmiI85o6bUhl upstream=Claude Platform on AWS
R1 part 2, agent.log: API call #2: model=anthropic/claude-sonnet-5.5 provider=openrouter in=12668 out=74 total=12742 latency=3.4s cache=12517/12668 (99%) write=149 id=gen-1796162637-IYukBARGhN9nXa4JIF7O upstream=Claude Platform on AWS
R1 part 2, agent.log: API call #3: model=anthropic/claude-sonnet-5.5 provider=openrouter in=12936 out=12 total=12948 latency=1.2s cache=12666/12936 (98%) write=268 id=gen-1796162639-xrNdryXwcKE7Yj7a1YuV upstream=Claude Platform on AWS
R1 part 2, stopgw: ✓ Stopped gateway for this profile   (and no ps line)
R1 part 2, grep -rlF with the key value: exit=1, no file name
```

### H13. How the model id that was served can be read from a log, for oMLX and for the hosted endpoint, and the refusal texts for a context limit or a memory limit

Result: live. oMLX has a source, the INFO line. The hosted endpoint through Hermes has "no source": measured in step R1, part 2 (2026-12-01, 22:04Z), with the hosted answers of the run of H12.

- oMLX. oMLX writes two lines for each chat request to `~/.omlx/logs/server.log`. The DEBUG line `Chat completion request received: model=<id>` names the model that was asked. The INFO line `Chat completion: model=<id>, ...` at the end of the request names the model that served it (`resolved_model`, code read). For the run of H2 both lines name `Inkling-2-Mini-oQ4e-mtp`. So the source of the served model for oMLX is the INFO line, and the text for `served_expect` of the cell is `Inkling-2-Mini-oQ4e-mtp`, character for character. The `model` field of the answer is `request.model` (code read): it echoes the asked id, so it is no proof of the served model. An id that oMLX does not have: the run with `-m Inkling-not-on-this-server` ended with exit 1 after 10 s, with the text "custom didn't answer after 3 attempts ... Provider said: HTTP 404: Model 'Inkling-not-on-this-server' not found. Available models: ...". The log has the DEBUG line with the asked id and the line `POST /v1/chat/completions → 404: Model 'Inkling-not-on-this-server' not found. Available models: ...` for each of the 3 tries, and no INFO line: no other model answered (`model.model_fallback` is `false`).
- Hosted (OpenRouter through Hermes), step R1, part 2: "no source", measured. The run `h12p2` of H12 got 3 answers. The grep for the hosted endpoint, `grep -o 'API call #[0-9]*: model=[^ ]* provider=openrouter.*' "$HERMES_HOME/logs/agent.log"`, prints one line for each answer, and the `model=` of each line is `anthropic/claude-sonnet-5.5`: the model that was asked (`agent.model`), not the model that was served. The rest of the line names the id of the answer (`id=gen-<id>`) and the provider that served it (`upstream=Claude Platform on AWS`), and no model. No other file of the home names a served model: the files with `claude-sonnet` are the same as in part 1 (two caches of model data, the two logs with the asked id, and two skill documents), the ids outside the caches and the skills are only `claude-sonnet-5.5`, and `sessions.model` and `session_model_usage.model` of `state.db` are `anthropic/claude-sonnet-5.5`, the asked id. The model that OpenRouter served is in its generation record only: `GET https://openrouter.ai/api/v1/generation?id=<the gen id of API call #1>` with the key gives `model` `anthropic/claude-sonnet-5.5-20260928` and `provider_name` `Claude Platform on AWS`. That is an HTTP call with the key, not a line that the runner can read, so the result for `served_expect` of `hermes-sonnet` is "no source". Two candidates for the person, not tried: the generation record of OpenRouter (the runner would need a reader with the key), and a Hermes shell hook on the event `post_api_request`, whose payload has `model` of the answer (`agent/api_request_hooks.py:150`; a hook needs the allowlist of `hermes hooks`). The text of part 1 follows.
- Hosted, part 1 (16:50Z): not measured. Each request of part 1 got HTTP 402 or HTTP 400, so no answer with a `model` field came. The code read of Phase V stays, and a second read of step R1 agrees with it: the line `API call #<n>: model=<id> provider=<p> in=<n> out=<n> ...` of `$HERMES_HOME/logs/agent.log` logs the configured model (`agent.model`), then the `id` of the answer, then `upstream=<provider>` when the answer has a `provider` field (`agent/turn_usage.py:226-236`). Hermes keeps no `model` field of an answer: its `served_model` reads only the headers of a LiteLLM proxy, and the `model` of the `system/init` stream line is the asked id of the `-m` flag (H12), written before the first request. So the result for the hosted endpoint was "no source" by the code, and part 2 confirmed it with live answers. Two candidates for the person in part 1, not tried then: the `upstream=` text of the `API call` line (the provider only, as part 2 shows), and the `id` of the answer with the generation lookup of OpenRouter (part 2: it names the served model, through an HTTP call with the key). The files of the hosted home that hold `claude-sonnet` are two caches of model data, the two logs with the asked id, and two skill documents. If step R2 keeps "no source", each run of the cell `hermes-sonnet` is void with `void_reason: model_mismatch` (plan 5.2, rule 3(b), #352), and #355 halts and asks the person. Step R2, part 2 (2026-12-01): "no source" holds, and the cell `hermes-sonnet` has the key `skip` in `test/acceptance/m3/cells.json`, the form of the answer "not possible" (`test/acceptance/M3.md`, part 12), by the decision of the orchestrator under the authority of the person of 2026-12-01. An id that OpenRouter does not have: exit 1 after 2 s, with "Model 'anthropic/claude-not-a-model' isn't available on OpenRouter. ... Provider said: HTTP 400: anthropic/claude-not-a-model is not a valid model ID".
- Hosted, step R2, part 3 (2026-12-01; decision of the orchestrator under the authority of the person): the generation record of OpenRouter is the source of the served model of `hermes-sonnet`. The runner reads the first `gen-` id of `logs/agent.log` of the home of the run, calls `GET https://openrouter.ai/api/v1/generation?id=<id>` with `OPENROUTER_API_KEY` in the header only, and takes `.data.model` (the lookup source of `served.hosted` in `test/acceptance/m3/clients/hermes/client.json`). `served_expect` of the cell is `anthropic/claude-sonnet-5.5-20260928`, and the cell has no `skip`. One call of the runner's reader with the id of API call #1 of `h12p2` gave that model again (2026-12-01). The "no source" above stays true for the files of Hermes.
- The refusal texts for a context limit or a memory limit. oMLX through Hermes: none met in step R1. The candidates of the code read stay: HTTP 400 with the code `context_length_exceeded` and the text `Prompt is too long: <n> tokens > <m> maximum context length`; HTTP 400 with `omlx_code` `prefill_memory_exceeded` and a text that starts `oMLX prefill memory guard rejected this prompt: `, or `prefill_memory_aborted` with `oMLX memory guard aborted this request mid-prefill: `; HTTP 507 for a model load that does not fit. The line form of a refusal in the log is live: `POST /v1/chat/completions → <status>: <text>` (the 404 lines of this block). Hosted: none met for a context limit or a memory limit. The refusals that step R1 met are no such limit: HTTP 402 "This request requires more credits, or fewer max_tokens. You requested up to 65536 tokens, but can only afford 2760. ..." and HTTP 402 "This request's maximum cost exceeds your available credits. Add credits, or lower max_tokens or prompt size." (H12), and HTTP 400 "anthropic/claude-not-a-model is not a valid model ID".

Kind: live (oMLX, the two runs with an id that the endpoint does not have, and the hosted source in part 2)
Date, versions: 2026-12-01 (step R1, 16:34Z, 16:50Z, and 16:51Z; part 2 22:04Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83 (part 2: e687d49), model `Inkling-2-Mini-oQ4e-mtp`, OpenRouter; the code read: 2026-11-26 and 2026-12-01
Command:

```sh
# code read
sed -n '5081,5085p;7310,7318p;5510,5511p;6713,6715p;1571,1575p;2486,2491p;1150,1152p' "$OMLX_SRC/server.py"
hs agent/served_model.py 3,10; hs agent/served_model.py 20,20; hs hermes_cli/stream_json.py 44,44
grep -n 'Chat completion: model=Qwen3.8-27B-MLX-4bit' ~/.omlx/logs/server.log.2026-11-21 | head -1
grep -n 'prefill memory guard rejected this prompt' ~/.omlx/logs/server.log.2026-11-19 | head -1
python3 -I -c "import json; print(json.load(open('$HOME/.omlx/settings.json'))['model']['model_fallback'])"   # one field only
# R1, 2026-12-01, oMLX, the lines of the run of H2 ($SPIKE/h2.omlx.log is the cut of server.log for that run): the asked model and the served model
grep 'Chat completion request received: model=' "$SPIKE/h2.omlx.log" | tail -1     # asked
grep 'Chat completion: model=' "$SPIKE/h2.omlx.log" | tail -1                      # served
grep -o 'Chat completion: model=[^,]*' "$SPIKE/h2.omlx.log" | sort | uniq -c
# R1, hosted, after the run of H12: look for a model id in the home (file names and the matched ids only, never a whole line)
grep -rl 'claude-sonnet' "$SPIKE/home-hosted" | grep -v request_dump
grep -rho 'claude-sonnet[-.0-9a-z]*' "$SPIKE/home-hosted" --include='*.json' --include='*.jsonl' --include='*.log' --exclude='request_dump_*' | sort | uniq -c
grep -n 'API call #' "$SPIKE/home-deferred/logs/agent.log" | head -1     # the line form, from a run with an answer (oMLX)
awk 'NR>=226 && NR<=234 {print "agent/turn_usage.py:" NR ": " $0}' "$SPIKE/hermes-ae2a81c/agent/turn_usage.py"
# R1, an id that the endpoint does not have
clean env HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Reply with the word ok." -t lba --max-turns 2 -m Inkling-not-on-this-server --format stream-json > "$SPIKE/h13-omlx-bad.out" 2> "$SPIKE/h13-omlx-bad.err"; echo "exit=$?"
grep -n "Inkling-not-on-this-server" "$SPIKE/h13-omlx-bad.omlx.log" | tail -2; stopgw "$SPIKE/home-deferred"; keep h13-omlx-bad
KEEP=OPENROUTER_API_KEY clean env HERMES_HOME="$SPIKE/home-hosted" "$H" chat -Q -q "Reply with the word ok." -t lba --max-turns 2 --provider openrouter -m anthropic/claude-not-a-model --format stream-json > "$SPIKE/h13-hosted-bad.out" 2> "$SPIKE/h13-hosted-bad.err"; echo "exit=$?"
jq -c 'select(.type=="result") | {exit_code, error}' "$SPIKE/h13-hosted-bad.out"; stopgw "$SPIKE/home-hosted"; keep h13-hosted-bad
# R1, part 2, 2026-12-01, hosted, after the run h12p2 of H12 (before its stopgw): the grep for the hosted endpoint, and the search for a served id
HH="$SPIKE/home-hosted-p2"
grep -o 'API call #[0-9]*: model=[^ ]* provider=openrouter.*' "$HH/logs/agent.log"
grep -rl 'claude-sonnet' "$HH" | grep -v request_dump
grep -rhoa 'claude-sonnet[-.0-9a-z]*' "$HH" --exclude='request_dump_*' --exclude-dir=cache --exclude-dir=skills | sort | uniq -c
sqlite3 "$HH/state.db" "select model, billing_provider from sessions"; sqlite3 "$HH/state.db" "select model, api_call_count from session_model_usage"
# the generation record of OpenRouter for the first answer, with the key only in a header that curl reads from its standard input
printf 'header = "Authorization: Bearer %s"\n' "$OPENROUTER_API_KEY" | curl -s -m 20 -K - 'https://openrouter.ai/api/v1/generation?id=gen-1796162633-hK3QSBV3TmiI85o6bUhl' | jq -c '.data | {model, provider_name}'
awk 'NR>=147 && NR<=152 {print "agent/api_request_hooks.py:" NR ": " $0}' "$SPIKE/hermes-ae2a81c/agent/api_request_hooks.py"
```

Output (cut to the lines that prove the result):

```text
omlx/server.py:5082:         f"Chat completion request received: model={request.model}, "
omlx/server.py:5083:         f"messages={len(request.messages)}, stream={request.stream}, "
omlx/server.py:7311:             f"Chat completion: model={resolved_model or request.model}, "
omlx/server.py:7314:             f"prompt: {last_output.prompt_tokens}, finish_reason={finish_reason}, "
omlx/server.py:5511:                 model=request.model,
omlx/server.py:6715:         model=request.model,
omlx/server.py:1572:             f"Model '{model_id}' not found. "
omlx/server.py:1575:         raise HTTPException(status_code=404, detail=detail)
omlx/server.py:2489:                 f"Prompt is too long: {num_prompt_tokens} tokens > "
omlx/server.py:2490:                 f"{max_ctx} maximum context length"
omlx/server.py:1151:         "oMLX prefill memory guard rejected this prompt: "
agent/served_model.py:3: A LiteLLM-style proxy answers with the configured alias in the body's ``model`` field and puts
agent/served_model.py:7: the header onto ``agent.last_served_model`` (``None`` when the response carried none, so a
agent/served_model.py:20: SERVED_MODEL_HEADERS: tuple[str, ...] = ("x-litellm-model-id", "x-litellm-model-api-base")
hermes_cli/stream_json.py:44:         self._emit({"type": "system", "subtype": "init", "model": model, "session_id": session_id})
~/.omlx/settings.json: model.model_fallback = False
server.log.2026-11-21:76: 2026-11-21 20:53:22,602 - omlx.server - INFO - [-] - Chat completion: model=Qwen3.8-27B-MLX-4bit, 87 tokens in 12.31s (12.6 tok/s), prompt: 13650, finish_reason=tool_calls, max_tokens=32768, request_max_tokens=None, stream_model_ttft=5.43s, stream_visible_ttft=5.44s
server.log.2026-11-19:23972: 2026-11-19 16:49:55,944 - omlx.server - WARNING - [-] - POST /v1/chat/completions → 400: oMLX prefill memory guard rejected this prompt: Prefill would require ~40.63 GB peak (current 28.54 GB + KV+SDPA 12.09 GB) but the prefill limit is 38.10 GB ...
R1, asked: 2026-12-01 08:34:23,281 - omlx.server - DEBUG - [-] - Chat completion request received: model=Inkling-2-Mini-oQ4e-mtp, messages=8, stream=True, max_tokens=None, temp=None
R1, served: 2026-12-01 08:34:25,277 - omlx.server - INFO - [-] - Chat completion: model=Inkling-2-Mini-oQ4e-mtp, 79 tokens in 1.99s (48.3 tok/s), prompt: 2549, finish_reason=stop, max_tokens=32768, request_max_tokens=None, stream_model_ttft=0.36s, stream_visible_ttft=0.40s
R1, served:    4 Chat completion: model=Inkling-2-Mini-oQ4e-mtp   (the four requests of the run)
R1, hosted home, files with claude-sonnet: cache/reasoning_caps.json, cache/openrouter_model_metadata.json, logs/errors.log, logs/agent.log, skills/autonomous-ai-agents/claude-code/SKILL.md, skills/autonomous-ai-agents/hermes-agent/references/providers-and-models.md
R1, hosted home, the ids: 3 claude-sonnet-4.5, 6 claude-sonnet-4.6, 6 claude-sonnet-5, 2 claude-sonnet-5-20260630, 15 claude-sonnet-5.5, 2 claude-sonnet-5.5-20260928, 3 claude-sonnet-latest   (model data of the caches and the asked id of the logs; no line of an answer)
R1, agent.log (oMLX): 2026-12-01 08:34:20,577 INFO [local-448c...] agent.conversation_loop: API call #1: model=Inkling-2-Mini-oQ4e-mtp provider=custom in=2001 out=77 total=2078 latency=6.6s id=chatcmpl-c821c78d
agent/turn_usage.py:226:     _rid = getattr(response, "id", None)
agent/turn_usage.py:228:     _upstream = getattr(response, "provider", None)
agent/turn_usage.py:230:         _ident += f" upstream={_upstream}"
agent/turn_usage.py:232:         "API call #%d: model=%s provider=%s in=%d out=%d total=%d latency=%.1fs%s%s",
agent/turn_usage.py:233:         agent.session_api_calls, agent.model, agent.provider or "unknown",
R1, oMLX, the id that it does not have: exit=1   (start 2026-12-01T16:50:04Z, end 16:50:14Z)
R1, h13-omlx-bad.out: {"type": "system", "subtype": "init", "model": "Inkling-not-on-this-server", "session_id": "", ...}
R1, h13-omlx-bad.out: {"type": "result", ..., "exit_code": 1, "text": "custom didn't answer after 3 attempts — it looks temporarily unavailable. ... Provider said: HTTP 404: Model 'Inkling-not-on-this-server' not found. Available models: Qwen3.8-27B-MLX-4bit, Qwen3.8-27B-MLX-8bit, GLM-4.7-Flash-8bit, Inkling-2-Mini-oQ4e-mtp, ...
R1, server.log: 2026-12-01 08:50:14,781 - omlx.server - DEBUG - [-] - Chat completion request received: model=Inkling-not-on-this-server, messages=2, stream=True, max_tokens=None, temp=None
R1, server.log: 2026-12-01 08:50:14,782 - omlx.server - WARNING - [-] - POST /v1/chat/completions → 404: Model 'Inkling-not-on-this-server' not found. Available models: Qwen3.8-27B-MLX-4bit, Qwen3.8-27B-MLX-8bit, GLM-4.7-Flash-8bit, Inkling-2-Mini-oQ4e-mtp, Llama-3.2-1B-Instruct-4bit, Qwen2.5-7B-Instruct-4bit, Qwen3-Coder-Next-4bit, Qwen3.6-35B-A3B-8bit
R1, hosted, the id that it does not have: exit=1   (start 16:51:51Z, end 16:51:53Z)
R1, h13-hosted-bad.out: {"exit_code":1,"error":"HTTP 400: anthropic/claude-not-a-model is not a valid model ID"}
R1 part 2, agent.log: API call #1: model=anthropic/claude-sonnet-5.5 provider=openrouter in=12521 out=62 total=12583 latency=2.6s write=12517 id=gen-1796162633-hK3QSBV3TmiI85o6bUhl upstream=Claude Platform on AWS   (and #2, #3 with the same model= and upstream=)
R1 part 2, files with claude-sonnet: cache/reasoning_caps.json, cache/openrouter_model_metadata.json, logs/agent.log, skills/autonomous-ai-agents/claude-code/SKILL.md, skills/autonomous-ai-agents/hermes-agent/references/providers-and-models.md
R1 part 2, the ids outside the caches, the skills, and the dumps: 64 claude-sonnet-5.5, and 7 more matches that are claude-sonnet-5.5 glued to the next field of a log line (claude-sonnet-5.5openrouterhttps, and claude-sonnet-5.5 followed by the hash of a line)
R1 part 2, state.db: anthropic/claude-sonnet-5.5|openrouter   and   anthropic/claude-sonnet-5.5|3
R1 part 2, the generation record: {"model":"anthropic/claude-sonnet-5.5-20260928","provider_name":"Claude Platform on AWS"}
agent/api_request_hooks.py:150:                 "model": getattr(response, "model", None),
agent/api_request_hooks.py:152:                 "upstream_provider": getattr(response, "provider", None),
```

### H14. The lines of the Hermes output that the runner and the measures read, and the cap of the stream

Result: live. `--format stream-json` writes one JSON object for each line, each with `timestamp`. The table has one line of each kind from the runs of step R1:

| Kind | The line (R1) | Command |
|---|---|---|
| Start | `{"type":"system","subtype":"init","model":"","session_id":"","timestamp":1796142849107}`. The `model` is empty when the model comes from `config.yaml`, and it is the asked id with `-m`. The `session_id` is empty in each run. | `jq -c 'select(.type=="system")'` |
| Tool call | `{"type":"tool_use","name":"mcp__lba__browser_status","tool_call_id":"call_1b84359c","input":{},"timestamp":1796142863271}`. In deferred mode the name is the LBA tool too, not `tool_call` (H6). | `jq -c 'select(.type=="tool_use")'` |
| Tool result | `{"type":"tool_result","name":"mcp__lba__browser_status","tool_call_id":"call_1b84359c","output":"{\"error\": \"{\\\"events\\\":[],\\\"code\\\":\\\"no_browser\\\",\\\"message\\\":\\\"no browser connected\\\",\\\"fix\\\":\\\"Call browser_launch.\\\",\\\"source\\\":\\\"builtin\\\"}\"}","duration_ms":6,"is_error":true,"timestamp":1796142863277}` | `jq -c 'select(.type=="tool_result")'` |
| Refused call (deferred mode, the schema check of `tool_call`) | not logged. The stream of a run with 4 refused calls of `tool_call` has `tool_use` lines only for `tool_search` and `tool_describe` (H8). The refusal is in the request dump of the next model request, as a tool message. | `jq -r '.request.body.messages[] \| select(.role=="tool") \| .content' <the last dump of the run>` |
| Call that the circuit breaker stopped (both modes, H9) | logged like a call that ran: a `tool_use` line and a `tool_result` line with `"is_error":true` and an `output` that starts `{"error": "MCP server 'lba' rejected the last 3 calls`. The audit file has no line for it. | `jq -c 'select(.type=="tool_result" and (.output \| test("rejected the last")))'` |
| Text of the model | `{"type":"text","text":"\n\nno","timestamp":1796142865188}`, one line for each part of the text | `jq -c 'select(.type=="text")'` |
| Prompt size of one request | not logged in the stream: the `result` line has only the sum of the run, `tokens.input`. Hermes logs it in `$HERMES_HOME/logs/agent.log`: `API call #1: model=Inkling-2-Mini-oQ4e-mtp provider=custom in=2001 out=77 total=2078 latency=6.6s id=chatcmpl-c821c78d`. | `grep -o 'API call #[0-9]*: .* in=[0-9]*' "$HERMES_HOME/logs/agent.log"` |
| Prompt size, oMLX | the INFO line of each request has `prompt: <n>`: `Chat completion: model=Inkling-2-Mini-oQ4e-mtp, 77 tokens in 3.19s (44.7 tok/s), prompt: 2001, finish_reason=tool_calls, ...`. The four requests of the H2 run: 2001, 2208, 2328, 2549. | `grep -o 'prompt: [0-9]*' "$SPIKE/h2.omlx.log"` |
| End | `{"type":"result","session_id":"local-448c...","exit_code":0,"text":"no_browser","tokens":{"input":9086,"output":248,"total":9334,"cache_read":6582,"cache_write":0},"duration_ms":16231,"timestamp":1796142865338}`. A failed run adds the key `error` (H11, H12). | `jq -c 'select(.type=="result")'` |

The cap of the stream: the stream cuts a result at 5,000 characters. Hermes connected to `test/fakeserver` behind the second tee script (MCP version `2025-11-25`), the model called `mcp__fake__big` with `{"size":6000}`, the `output` in the stream line has 5,003 characters and ends with `...`, and the text block in the tee log of the server has 6,000 characters. An MCP text result reaches the model as `{"result": "<text>"}`, and a result with `isError: true` as `{"error": "<text>"}`. So the stream is no whole source of a result, and the whole source is the copy of the stdout of `lba mcp` that the tee script keeps (#352, #360, #361).
Kind: live
Date, versions: 2026-12-01 (step R1, 16:34Z to 16:47Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26
Command:

```sh
# code read
hs hermes_cli/stream_json.py 1,15; hs hermes_cli/stream_json.py 44,44; hs hermes_cli/stream_json.py 71,85; hs hermes_cli/stream_json.py 91,96
hs tools/mcp_tool_handlers.py 801,802; hs tools/mcp_tool_handlers.py 815,816
# R1, 2026-12-01: the lines of the table are from h2.out, h2.omlx.log, the H8 runs, and logs/agent.log of home-deferred
jq -c 'select(.type=="tool_use")' "$SPIKE/h8-deferred-required.out" | jq -r .name | sort | uniq -c     # a run with 4 refused calls
jq -c 'select(.type=="tool_result" and (.output | test("rejected the last"))) | {name, is_error}' "$SPIKE/h8-eager-variant.out"
# R1: the cap test, with the home home-eager-fake: the config.yaml of home-eager with a second server entry:
#   fake: { command: /Users/cleo/lba-m3-spike/tee-fake.sh, args: [], env: { FAKE_BIN: /Users/cleo/lba-m3-spike/fakeserver,
#           SPIKE_IN_LOG: /Users/cleo/lba-m3-spike/in-fake.jsonl, SPIKE_OUT_LOG: /Users/cleo/lba-m3-spike/out-fake.jsonl } }
clean env HERMES_HOME="$SPIKE/home-eager-fake" "$H" chat -Q -q "Call the tool big of the server fake with size 6000. Then reply with the length of its text." -t lba,fake --max-turns 4 --format stream-json > "$SPIKE/h14-big.out" 2> "$SPIKE/h14-big.err"; echo "exit=$?"
jq -r 'select(.type=="tool_use") | .name + " " + (.input|tostring)' "$SPIKE/h14-big.out"
jq -r 'select(.type=="tool_result" and .name=="mcp__fake__big") | .output | length' "$SPIKE/h14-big.out"
jq -r 'select(.type=="tool_result" and .name=="mcp__fake__big") | .output[-3:]' "$SPIKE/h14-big.out"
jq -r 'select(.result.content != null) | .result.content[0].text | length' "$SPIKE/out-fake.jsonl"
stopgw "$SPIKE/home-eager-fake"; keep h14     # and the two tee logs of the server fake moved to h14.in-fake.jsonl and h14.out-fake.jsonl
```

Output (cut to the lines that prove the result):

```text
hermes_cli/stream_json.py:4: ``system/init`` → ``text`` deltas / ``tool_use`` / ``tool_result`` → one terminal ``result``
hermes_cli/stream_json.py:15: _TOOL_OUTPUT_CAP = 5000
hermes_cli/stream_json.py:73:             payload: dict[str, Any] = {"type": "tool_use", "name": name}
hermes_cli/stream_json.py:82:             self._emit({"type": "tool_result", "name": name,
hermes_cli/stream_json.py:84:                         "output": output if len(output) <= _TOOL_OUTPUT_CAP else output[:_TOOL_OUTPUT_CAP] + "...",
hermes_cli/stream_json.py:85:                         "duration_ms": int(float(duration) * 1000), "is_error": bool(kwargs.get("is_error", False))})
hermes_cli/stream_json.py:91:         payload = {"type": "result", "session_id": session_id or self._session_id, "exit_code": exit_code,
hermes_cli/stream_json.py:93:                    "tokens": {"input": data.get("input_tokens") or 0, "output": data.get("output_tokens") or 0,
tools/mcp_tool_handlers.py:816:         return json.dumps({"result": text_result}, ensure_ascii=False)
test/fakeserver/main.go:39: {"name": "big", "description": "Return size bytes of text.", ...}
R1, h8-deferred-required.out:    1 tool_describe and    1 tool_search   (and no other tool_use line, though the model made 4 calls of tool_call)
R1, h8-eager-variant.out: {"name":"mcp__lba__act","is_error":true}
R1, the cap test: exit=0   (start 2026-12-01T16:47:23Z, end 16:47:38Z)
R1: mcp__fake__big {"size":6000}
R1: 5003   (the length of the output in the stream line)
R1: ...    (its last 3 characters; it starts {"result": "xxxx)
R1: 6000   (the length of the text block in the tee log of the server)
R1, the last text of the model: The tool returned a text of 6000 characters.
```

### H15. The settings of one model request as each endpoint got it

Result: live.

- oMLX, as it got the request of H2 from Hermes. The DEBUG line of the request has `max_tokens=None, temp=None`: Hermes sent neither. The DEBUG line `Sampling params:` has the values that oMLX then used: `temperature=1.0, top_p=0.95, top_k=0, repetition_penalty=1.0, ..., max_tokens=32768`. For each value oMLX takes the request, then the settings of the model, then the global settings (code read; `force_sampling` is `false`). So: `temperature` not sent, 1.0 from the entry of the model in `~/.omlx/model_settings.json` (the global value is 1.0 too); `top_p` not sent, the global 0.95; `top_k` not sent, the global 0 (off); the output token limit not sent, 32,768 (the global `sampling.max_tokens`, and `max_tokens` of the model in `/v1/models/status`). The context limit: 1,048,576 tokens (`max_context_window` of the model in `/v1/models/status`), and Hermes found the same value: `Model context warmed: Inkling-2-Mini-oQ4e-mtp -> 1048576 tokens (detected)` in `logs/agent.log`.
- The thinking setting on oMLX. Hermes sends `reasoning_effort: "medium"` (the request dump; `agent.reasoning_effort` is not set). The entry of the model has `enable_thinking: false`, and `/v1/models/status` has `thinking_default: null` and `reasoning_levels` `["low","medium","high","xhigh","max"]`. Three direct requests to `/v1/chat/completions` show what the model does: with `reasoning_effort` `"none"`, with `"medium"`, and with no such key, each answer has a `reasoning_content` and from 38 to 46 `reasoning_tokens`. So the model `Inkling-2-Mini-oQ4e-mtp` reasons in each case, and `enable_thinking: false` does not stop it. The value `"medium"` reaches the prompt: that request has 29 prompt tokens, and the two others have 27.
- Hermes (the provider `custom`), the request body as the dump has it: the keys `messages`, `model`, `reasoning_effort`, and `tools`, and no `temperature`, `top_p`, `top_k`, or `max_tokens`. Hermes config keys: `agent.reasoning_effort` and `--reasoning`; the key of the context length is `model.context_length` (`hermes_cli/config_defaults.py:2006`). No config key of `temperature`, `top_p`, `top_k`, or `max_tokens` for the main model was found (code read).
- Hosted (OpenRouter), the request as Hermes sent it (the dump of H12; OpenRouter refused it, so this is what the endpoint got, and no answer shows what it applied): the keys `extra_body` (only `session_id`), `messages`, `model`, and `tools`. `temperature`, `top_p`, `top_k`, the output token limit, and a reasoning setting are each not sent in the first request: the default of the endpoint applies. For the output token limit, the first answer of OpenRouter names what it applied: "You requested up to 65536 tokens". After that answer Hermes sent the request one more time with `max_tokens` 2696 (H12). No file of the home names a default of `temperature`, `top_p`, or `top_k`. The files of the home that name other defaults: `cache/openrouter_model_metadata.json` has `context_length` 1000000 and `max_completion_tokens` 128000 for `anthropic/claude-sonnet-5.5`, and `cache/reasoning_caps.json` has `supports_reasoning: true`, `supported_efforts` `["max","xhigh","high","medium","low"]`, and `mandatory: true`. The code read of Phase V expected `reasoning_effort: "medium"` on this profile too; the dump has no such key. The context limit that Hermes used in the run of H12: 256,000 tokens, because the model came from the `-m` flag and not from `config.yaml` (`No model id provided for context length resolution — defaulting to 256,000 tokens`); the template of #352 writes the model into `config.yaml`, so its value can differ. Step R1, part 2 (2026-12-01, 22:03Z): the first request of the run `h12p2`, which OpenRouter answered, has the same keys (`extra_body` with only `session_id`, `messages`, `model`, and `tools`), so none of `temperature`, `top_p`, `top_k`, the output token limit, or a reasoning setting is sent, and the context limit of Hermes is again the default 256,000 tokens; its `tools` array has the 3 objects of deferred mode, 3,094 bytes as compact JSON (H16).

Kind: live
Date, versions: 2026-12-01 (step R1, 16:34Z and 16:50Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`, OpenRouter; the code read: 2026-11-26
Command:

```sh
# code read
sed -n '1906,1911p;1952,1976p;2017,2026p' "$OMLX_SRC/server.py"
python3 -I -c "import json; print(json.dumps(json.load(open('$HOME/.omlx/settings.json'))['sampling']))"
python3 -I -c "import json; print(json.dumps(json.load(open('$HOME/.omlx/model_settings.json'))['models']['Qwen3.8-27B-MLX-4bit'], sort_keys=True))"
hs agent/transports/chat_completions.py 389,403; git --no-lazy-fetch -C "$HERMES_SRC" grep -c -E 'top_p|top_k' ae2a81c -- agent/transports/chat_completions.py
hs plugins/model-providers/custom/__init__.py 46,54; hs plugins/model-providers/custom/__init__.py 82,83
# R1, 2026-12-01, oMLX: the two DEBUG lines of the last request of H2
grep 'Chat completion request received: model=' "$SPIKE/h2.omlx.log" | tail -1; grep 'Sampling params:' "$SPIKE/h2.omlx.log" | tail -1
python3 -I -c "import json; print(json.dumps(json.load(open('$HOME/.omlx/model_settings.json'))['models']['Inkling-2-Mini-oQ4e-mtp'], sort_keys=True))"
curl -s http://127.0.0.1:8000/v1/models/status | jq -c '.models[] | select(.id=="Inkling-2-Mini-oQ4e-mtp") | {max_context_window, max_tokens, thinking_default, reasoning_levels}'
grep 'Model context warmed' "$SPIKE/home-deferred/logs/agent.log" | head -1; grep 'context length resolution' "$SPIKE/home-hosted/logs/agent.log" | head -1
# R1, each endpoint: the request body as Hermes sent it (the dump runs of H16 and H12)
for d in h16-omlx-deferred h12; do jq -c '.request.body | {keys: keys, model, temperature, top_p, top_k, max_tokens, max_completion_tokens, reasoning_effort, reasoning}' "$(firstdump "$SPIKE/$d.dumps")"; done
jq -c '."anthropic/claude-sonnet-5.5" | {context_length, max_completion_tokens}' "$SPIKE/home-hosted/cache/openrouter_model_metadata.json"
# R1: the three direct requests (<effort line> is "reasoning_effort":"none", "reasoning_effort":"medium", or no line)
curl -s http://127.0.0.1:8000/v1/chat/completions -H 'Content-Type: application/json' -d '{"model":"Inkling-2-Mini-oQ4e-mtp","messages":[{"role":"user","content":"What is 17 times 23? Reply with the number only."}],"max_tokens":600,<effort line>}' | jq -c '{content: .choices[0].message.content, reasoning_len: (.choices[0].message.reasoning_content|length), prompt_tokens: .usage.prompt_tokens, reasoning_tokens: .usage.completion_tokens_details.reasoning_tokens}'
```

Output (cut to the lines that prove the result):

```text
omlx/server.py:1907:     - If force_sampling is True (global or model level): force sampling knobs
omlx/server.py:1911:     - Otherwise: request > model settings > ocr_defaults > global defaults.
omlx/server.py:1953:         if req_temperature is not None:
omlx/server.py:1955:         elif model_settings and model_settings.temperature is not None:
omlx/server.py:1960:             temperature = global_sampling.temperature
omlx/server.py:2026:         max_tokens = global_sampling.max_tokens
~/.omlx/settings.json sampling: {"max_context_window": 32768, "max_context_window_policy": null, "max_tokens": 32768, "temperature": 1.0, "top_p": 0.95, "top_k": 0, "repetition_penalty": 1.0}
agent/transports/chat_completions.py:398:         if profile.fixed_temperature is OMIT_TEMPERATURE:
agent/transports/chat_completions.py:400:         elif profile.fixed_temperature is not None:
agent/transports/chat_completions.py:402:         elif params.get("temperature") is not None:
agent/transports/chat_completions.py (git grep -c top_p|top_k): no line, exit 1 (git grep -c prints no line for a file with no match)
plugins/model-providers/custom/__init__.py:47:         """Unset ``agent.reasoning_effort`` → ``medium``, as on the Nous / OpenRouter profiles.
plugins/model-providers/custom/__init__.py:54:         return {"enabled": True, "effort": "medium"}
plugins/model-providers/custom/__init__.py:83:                 top_level["reasoning_effort"] = clamp_effort(effort, OPENAI_COMPAT_WIRE_EFFORTS)
R1: 2026-12-01 08:34:23,281 - omlx.server - DEBUG - [-] - Chat completion request received: model=Inkling-2-Mini-oQ4e-mtp, messages=8, stream=True, max_tokens=None, temp=None
R1: 2026-12-01 08:34:23,284 - omlx.server - DEBUG - [-] - Sampling params: temperature=1.0, top_p=0.95, top_k=0, repetition_penalty=1.0, min_p=0.0, presence_penalty=0.0, frequency_penalty=0.0, max_tokens=32768, xtc_probability=0.0, xtc_threshold=0.1 (model: Inkling-2-Mini-oQ4e-mtp)
R1, /v1/models/status: {"max_context_window":1048576,"max_tokens":32768,"thinking_default":null,"reasoning_levels":["low","medium","high","xhigh","max"]}
R1, agent.log: 2026-12-01 08:34:12,594 INFO gateway.run: Model context warmed: Inkling-2-Mini-oQ4e-mtp -> 1048576 tokens (detected)
R1, agent.log (hosted): 2026-12-01 08:50:46,054 INFO agent.model_metadata: No model id provided for context length resolution — defaulting to 256,000 tokens.
R1, the dump, oMLX: {"keys":["messages","model","reasoning_effort","tools"],"model":"Inkling-2-Mini-oQ4e-mtp","temperature":null,"top_p":null,"top_k":null,"max_tokens":null,"max_completion_tokens":null,"reasoning_effort":"medium","reasoning":null}
R1, the dump, hosted: {"keys":["extra_body","messages","model","tools"],"model":"anthropic/claude-sonnet-5.5","temperature":null,"top_p":null,"top_k":null,"max_tokens":null,"max_completion_tokens":null,"reasoning_effort":null,"reasoning":null}
R1, the metadata cache: {"context_length":1000000,"max_completion_tokens":128000}
R1, direct, "none":   {"content":"391","reasoning_len":121,"prompt_tokens":27,"reasoning_tokens":41}
R1, direct, "medium": {"content":"391","reasoning_len":130,"prompt_tokens":29,"reasoning_tokens":46}
R1, direct, no key:   {"content":"391","reasoning_len":107,"prompt_tokens":27,"reasoning_tokens":38}
```

The entry of `Inkling-2-Mini-oQ4e-mtp` in `~/.omlx/model_settings.json`, read on 2026-12-01 (the model of step R1):

```json
{"a8_prefill_min_tokens": 128, "activation_fp16_enabled": false, "deepseek_v41_engram_ssd_offload": false, "dflash_enabled": false, "embedding_audio_enabled": false, "enable_thinking": false, "force_sampling": false, "guided_grammar_enabled": false, "hy4_engram_ssd_offload": false, "is_default": true, "is_favorite": false, "is_hidden": false, "is_pinned": false, "moe_expert_offload_enabled": false, "moe_expert_offload_resident_fraction": 0.25, "mtp_enabled": false, "qwen35_ane_prefill_cpu_down_fraction": 0.0, "qwen35_ane_prefill_cpu_enabled": false, "qwen35_ane_prefill_cpu_fraction": 0.135, "qwen35_ane_prefill_cpu_gdn_fraction": 0.0, "qwen35_ane_prefill_cpu_shared_resource": true, "qwen35_ane_prefill_cpu_threads": 8, "qwen35_ane_prefill_dual_ane": true, "qwen35_ane_prefill_enabled": false, "qwen35_ane_prefill_fused_down": false, "qwen35_ane_prefill_gdn": true, "qwen35_ane_prefill_gdn_fraction": 0.5, "qwen35_ane_prefill_gdn_max_layers": 48, "qwen35_ane_prefill_max_layers": 64, "qwen35_ane_prefill_sequence_length": 2048, "qwen35_ane_prefill_shared_fraction": 1.0, "qwen35_ane_prefill_tail_padding_min_tokens": 0, "qwen4_gdn_decode_wide_proj": false, "qwen4_ple_ssd_offload": false, "specprefill_enabled": false, "temperature": 1.0, "thinking_budget_enabled": false, "trust_remote_code": false, "turboquant_kv_bits": 4.0, "turboquant_kv_enabled": false, "turboquant_kv_scheme": "turboquant", "turboquant_skip_last": true, "vlm_mtp_enabled": false}
```

The entry of `Qwen3.8-27B-MLX-4bit` in `~/.omlx/model_settings.json` (lines 4 to 51 of the file, read 2026-11-26; the model of the issue, which step R1 did not run):

```json
{"a8_prefill_enabled": false, "a8_prefill_min_tokens": 128, "activation_fp16_enabled": false, "deepseek_v41_ced_prefill_enabled": false, "deepseek_v41_engram_ssd_offload": false, "dflash_draft_quant_enabled": false, "dflash_enabled": false, "embedding_audio_enabled": false, "enable_thinking": false, "force_sampling": false, "guided_grammar_enabled": false, "hy4_engram_ssd_offload": false, "is_default": false, "is_favorite": false, "is_hidden": false, "is_pinned": false, "moe_expert_offload_enabled": false, "moe_expert_offload_resident_fraction": 0.25, "mtp_enabled": false, "qwen35_ane_prefill_cpu_down_fraction": 0.0, "qwen35_ane_prefill_cpu_enabled": false, "qwen35_ane_prefill_cpu_fraction": 0.135, "qwen35_ane_prefill_cpu_gdn_fraction": 0.0, "qwen35_ane_prefill_cpu_shared_resource": true, "qwen35_ane_prefill_cpu_threads": 8, "qwen35_ane_prefill_dual_ane": true, "qwen35_ane_prefill_enabled": false, "qwen35_ane_prefill_fraction": 0.53, "qwen35_ane_prefill_fused_down": false, "qwen35_ane_prefill_gdn": true, "qwen35_ane_prefill_gdn_fraction": 0.5, "qwen35_ane_prefill_gdn_max_layers": 48, "qwen35_ane_prefill_max_layers": 64, "qwen35_ane_prefill_sequence_length": 2048, "qwen35_ane_prefill_shared_fraction": 1.0, "qwen35_ane_prefill_tail_padding_min_tokens": 0, "qwen4_gdn_decode_wide_proj": false, "qwen4_ple_ssd_offload": false, "specprefill_enabled": false, "thinking_budget_enabled": false, "trust_remote_code": false, "turboquant_kv_bits": 4.0, "turboquant_kv_enabled": false, "turboquant_kv_scheme": "turboquant", "turboquant_skip_last": true, "vlm_mtp_enabled": false}
```

### H16. Where the full `tools` array of the first model request can be read, for each endpoint and mode

Result: live. Each of the four places has a source, the request dump of Hermes, and the counts of step R1 are in the table:

| Place | Source | Command (R1) | Tool objects (R1) |
|---|---|---|---|
| `omlx`, `eager` | Hermes request dump: with `HERMES_DUMP_REQUESTS=1` in the environment of the gateway, Hermes writes each model request (reason `preflight`) to `$HERMES_HOME/sessions/request_dump_<session>_<time>.json`, with `request.body` = the request less `timeout` (the key masked). Second source, not used: oMLX at the log level `trace` writes `Incoming POST /v1/chat/completions — body: <json>` to `server.log`; the remote Mac runs oMLX at `debug`, so that source needs a change of the server of the person. | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/h5.dumps")"` | 13: the 13 LBA tools as `mcp__lba__<tool>` |
| `omlx`, `deferred` | The same dump. | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/h16-omlx-deferred.dumps")"` | 3: `tool_search`, `tool_describe`, `tool_call` |
| `hosted`, `eager` | The same dump (the dump is the request that Hermes builds, for each provider). | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/h16-hosted-eager.dumps")"` | 13: the 13 LBA tools as `mcp__lba__<tool>` |
| `hosted`, `deferred` | The same dump. | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/h12.dumps")"` | 3: `tool_search`, `tool_describe`, `tool_call` |

Hermes writes the dump before it sends the request, so the two hosted places have their dump though OpenRouter refused each request (H12). In step R1 the dumps of a run were moved from the home to `$SPIKE/<name>.dumps` after the run (`dumps` in the setup), so that the first dump of a folder is the first request of that run. The gateway takes its environment when the client starts it (H7), so the variable is set on the command of the first run of a home, or the gateway of the home is stopped first. `$SPIKE/home-hosted-eager/config.yaml` is the `config.yaml` of `home-hosted` with the `tools.tool_search` lines of the eager home added at the end. The files of one session sort by time in their names. In the deferred run on oMLX each of the 4 requests of the run has the same 3 tool objects.
Kind: live
Date, versions: 2026-12-01 (step R1, 16:35Z to 16:51Z), Hermes `ae2a81c`, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`, OpenRouter with `anthropic/claude-sonnet-5.5`; the code read: 2026-11-26
Command:

```sh
# code read
hs agent/turn_api_request.py 206,207; hs agent/agent_runtime_helpers.py 1523,1525; hs agent/agent_runtime_helpers.py 1555,1559
hs agent/agent_init.py 1084,1085
sed -n '1279,1293p;1329,1335p;1437,1437p' "$OMLX_SRC/server.py"; sed -n '1276,1277p' "$OMLX_SRC/settings.py"
python3 -I -c "import json; print(json.load(open('$HOME/.omlx/settings.json'))['server']['log_level'])"
# R1, 2026-12-01: the dump runs (home-eager has its dump from H5, and home-hosted from H12)
clean env HERMES_HOME="$SPIKE/home-deferred" HERMES_DUMP_REQUESTS=1 "$H" chat -Q -q "$P1" -t lba --max-turns 6 --format stream-json > "$SPIKE/h16-omlx-deferred.out" 2> "$SPIKE/h16-omlx-deferred.err"; echo "exit=$?"
stopgw "$SPIKE/home-deferred"; keep h16-omlx-deferred; dumps "$SPIKE/home-deferred" h16-omlx-deferred
KEEP=OPENROUTER_API_KEY clean env HERMES_HOME="$SPIKE/home-hosted-eager" HERMES_DUMP_REQUESTS=1 "$H" chat -Q -q "$P1" -t lba --max-turns 6 --provider openrouter -m anthropic/claude-sonnet-5.5 --format stream-json > "$SPIKE/h16-hosted-eager.out" 2> "$SPIKE/h16-hosted-eager.err"; echo "exit=$?"
stopgw "$SPIKE/home-hosted-eager"; keep h16-hosted-eager; dumps "$SPIKE/home-hosted-eager" h16-hosted-eager
for d in h5 h16-omlx-deferred h12 h16-hosted-eager; do f=$(firstdump "$SPIKE/$d.dumps"); echo "$d $(jq '.request.body.tools | length' "$f") $(jq -c '.reason' "$f")"; done
jq -c '[.request.body.tools[].function.name]' "$(firstdump "$SPIKE/h12.dumps")"
```

Output (cut to the lines that prove the result):

```text
agent/turn_api_request.py:206:     if env_var_enabled("HERMES_DUMP_REQUESTS"):
agent/turn_api_request.py:207:         agent._dump_api_request_debug(api_kwargs, reason="preflight")
agent/agent_runtime_helpers.py:1525:         body = {k: v for k, v in copy.deepcopy(api_kwargs).items() if v is not None and k != "timeout"}
agent/agent_runtime_helpers.py:1555:         dump_file = agent.logs_dir / f"request_dump_{safe_sid}_{datetime.now().strftime('%Y%m%d_%H%M%S_%f')}.json"
agent/agent_runtime_helpers.py:1558:         from agent.redact_structured import redact_structured
agent/agent_init.py:1085:     agent.logs_dir = get_hermes_home() / "sessions"
omlx/server.py:1280:     """Pure ASGI middleware for trace-level request body logging.
omlx/server.py:1293:             or not logger.isEnabledFor(5)
omlx/server.py:1331:             "Incoming %s %s — body: %s",
omlx/server.py:1437: app.add_middleware(DebugRequestLoggingMiddleware)
omlx/settings.py:1276:         if log_level := os.getenv("OMLX_LOG_LEVEL"):
~/.omlx/settings.json server.log_level: debug
R1, h16-omlx-deferred: exit=0   (start 2026-12-01T16:36:03Z, end 16:36:12Z; 4 dumps)
R1, h16-hosted-eager: exit=1   (start 16:51:44Z, end 16:51:47Z; the error is the HTTP 402 of H12)
R1: h5 13 "preflight"
R1: h16-omlx-deferred 3 "preflight"
R1: h12 3 "preflight"
R1: h16-hosted-eager 13 "preflight"
R1, h12: ["tool_search","tool_describe","tool_call"]
```

### Facts of this section that differ from the spec or the plan

Each row of Phase V is a code read of `ae2a81c` or of oMLX 0.8.3. The last column has the result of step R1. Step R2 settles each row that needs a change.

| Fact | Spec or plan text | Code read | Done in Phase V | Step R1, 2026-12-01 |
|---|---|---|---|---|
| H5 | Spec `:315` (anchor `hermes-names`): "Hermes drops an MCP tool whose name a built-in toolset owns" | Each MCP tool is registered as `mcp__<server>__<tool>`, and the owner check runs on that name, so no LBA tool is dropped by a name match. Certain from the code. | The correction sentence of 2026-11-26 is on the line. | Live: 13 of 13 names reach the model. The fact agrees with the corrected line: no spec change. |
| H4 | Spec `:1344` (anchor `wait-progress`), `:116`, `:709`: Hermes sends no progress token | Yes, in both formats, by the code. | No spec change; for R2. | Live: yes, in both formats. The fact disagrees with the spec. R1 changes no spec line (the rule of step R1); the correction sentence of H4 is for R2. |
| H1 | Issue H1 criterion: `rev-parse --short HEAD` of the checkout prints `ae2a81c` | The checkout is at `8fc0374447` and must not move (#384); the build comes from a `git archive` whose id `git get-tar-commit-id` prints. | The check of R1 is the id of the archive. | Live: the archive id is `ae2a81ccc00e9b7c06301523e5bb09608397149c`, and `HEAD` stayed at `8fc0374447`. |
| H11 | Issue H11: `--run-budget` as the time limit of a run | `--run-budget` is soft: a notice at 80 percent and a cap on stall timeouts; nothing stops the turn at its end. The runner must stop a run by pid. | For #352. | Live: soft (a run of 52 s under a budget of 20 s). New: with `--format stream-json` the flag is refused with exit 2. |
| H12 | Plan 7.4: the model id `claude-sonnet-5-5` | That is the form of the provider `anthropic`; with `openrouter` the id is `anthropic/claude-sonnet-5.5`. | For #352 (`cells.json`). | Live for the id form (HTTP 402 for the account with this id, HTTP 400 for a wrong id). No hosted answer: the account has no credits. Part 2 (2026-12-01, 22:03Z): with credits, the audit line pair of `browser_status` through `anthropic/claude-sonnet-5.5`, with only the variable and a new home. |
| H13 | Plan 7.4, "Served model": the first form is the `model` field of the answer | oMLX echoes the asked id in that field, so it is no proof; the served id is in the INFO line of `server.log`. Hermes keeps no `model` field of an OpenRouter answer: "no source" for the hosted endpoint, by the code. | For #352 and #355. | Live for oMLX: the INFO line names `Inkling-2-Mini-oQ4e-mtp`. Hosted: not measured (no answer). Part 2: hosted "no source", measured; the generation record of OpenRouter names `anthropic/claude-sonnet-5.5-20260928`, through an HTTP call with the key only. |
| H7 | Spec `:171`: the parent of the server is "the Hermes Python process" | It is the Hermes gateway process of the home (or the tee script), not the `hermes` command that the person started. | None (not wrong, more exact); for R2. | Live: the parent of `lba mcp` is the tee script, and its parent is the gateway (`... -m hermes_cli.main --profile default gateway run --quiet --idle-exit`). |
| H5, H6 | `docs/DEV_SETUP.md`, "Hermes": leave the `browser` toolset out because of the name drop | No name drop at `ae2a81c` (H5). | None: `docs/DEV_SETUP.md` belongs to #369. | No change. |

### Facts of step R1 for step R2 (Hermes)

Step R1 changed none of these files. Each row has the live fact, its block, and each value of Phase V that it touches. The person answers on the rows marked "decision" before the patch of step R2. Note of 2026-12-01 (step R2, part 1, of #384): the patch of part 1 made each change of this table that needs no hosted run and no decision of the person, and it renamed the cell ids to `hermes-inkling` and `claude-inkling`. The rows of H8 and H9 (the T9 form), H12, hosted H13, K14, K15, and K16 wait for part 2. Each line number of this table is of the tree at 0015f77, before that patch. Note of 2026-12-01 (step R2, part 2): part 2 settled the rows of H8 and H9, H12, and hosted H13 (the last column of each row says how). One text of the row of H8 and H9 differs from the runner: by `judge` (`test/gate/clientrun/run.go`), the result `client_stopped` needs an audit file with no `end` line of the T9 tool, so a run with 3 `bad_args` end lines in which the circuit breaker answered the fourth call is `fail` (the check `t9`), with `client_stopped_calls` 1.

| Fact of step R1 | Block | Value of Phase V that it changes |
|---|---|---|
| The local model is `Inkling-2-Mini-oQ4e-mtp` (ruling of 2026-12-01). The text that oMLX logs for the served model through Hermes is `Inkling-2-Mini-oQ4e-mtp`. | H13, H15 | `test/acceptance/m3/cells.json:2` (`model`, and `served_expect` `null`); `test/acceptance/M3.md:37`, `:41`, `:49`, `:392`, `:408`, `:519`; `test/README.md:1317`; `docs/M3_PROJECT_PLAN.md:106`, `:332`. Decision: the cell id `hermes-qwen`. |
| The context limit of the model is 1,048,576 tokens (the Qwen model has 262,144). oMLX used `temperature` 1.0, `top_p` 0.95, `top_k` 0, and `max_tokens` 32768 for a Hermes request, and Hermes sent only `reasoning_effort: "medium"`. The model reasons with each value of `reasoning_effort`, also `"none"`. | H15 | `test/acceptance/m3/cells.json:5-6` (`sampling` of `hermes-qwen`: each key is `null`, and `thinking` is `{"reasoning_effort": "medium"}`); `test/acceptance/M3.md:41`, `:47`, `:49`. |
| No context limit or memory limit refusal was met with the new model. | H13 | `test/acceptance/m3/cells.json:4` (`limit_texts`, from the code read): no change from a run. |
| Decision: T9 has no path through Hermes `ae2a81c` as the task is written. The circuit breaker of the Hermes MCP client stops each call to `lba` for 60 s after 3 error results in a row, so the fourth identical call does not reach LBA, and no run gave `repeated_failure`. The runner then gives `client_stopped` (the model made the fourth call) or `fail` (it did not). The breaker also counts each other LBA error result (code read), which can pause LBA for 60 s in a T8 or T23 run. | H8, H9 | `test/acceptance/m3/cells.json:3` and `:9` (`t9_task` `t9-variant` of the two Hermes cells); `test/acceptance/m3/chains/cc3.json:6-13` (the rows `CC3-hermes-qwen` and `CC3-hermes-sonnet` expect `client_stopped_calls` 0 and the check `t9`); `test/acceptance/M3.md:555` (the T9 grid); the spec text of T9 for Hermes (`BROWSER_AGENT_SPEC.md:253`). Part 2: decided by the orchestrator under the authority of the person (2026-12-01): the two rows want `bad_args` 3 and `repeated_failure` 0, with the key `accepted` (the block H8); the spec line has the dated decision. |
| With `--format stream-json` Hermes refuses `--run-budget` (exit 2, no turn). The key `agent.run_budget_seconds` of `config.yaml` is the form that the stream form takes, and it is soft too. | H11 | `test/acceptance/m3/clients/hermes/client.json:2-3` (the `argv` has `--format stream-json` and `--run-budget $limit_s`): each run of a Hermes cell would end with exit 2. |
| Decision: OpenRouter refuses each request of `anthropic/claude-sonnet-5.5` with HTTP 402, because the account of the key has no credits. No hosted answer came through Hermes. | H12 | No file. The person adds credits; then the hosted parts of H12 and H13 run again. Until then each run of the cell `hermes-sonnet` ends with an endpoint refusal. Part 2: the person added credits, and the run gave the audit line pair; no file changes for H12. |
| The served model of the hosted endpoint through Hermes: "no source" by the code, not measured live. | H13 | `test/acceptance/m3/cells.json:8` (`served_expect` `null` of `hermes-sonnet`); `test/acceptance/m3/clients/hermes/client.json:28-30` (`served` has only `omlx`); `test/acceptance/M3.md:42`. Decision of #355 if it stays "no source". Part 2: "no source", measured; `hermes-sonnet` has the key `skip` in `cells.json` (the answer "not possible"), and `served_expect` stays `null`. Part 3 (2026-12-01): the generation record of OpenRouter is the source (a lookup source in `served.hosted`), the `skip` is gone, and `served_expect` is `anthropic/claude-sonnet-5.5-20260928`. |
| Hermes sends an MCP progress token in both output formats. | H4 | `BROWSER_AGENT_SPEC.md:1344`, `:116`, `:709`: the correction sentence of H4. |
| In deferred mode the stream names the LBA tool of a `tool_call` that passed, and it has no line for a `tool_call` that the schema check refused. A call that the circuit breaker stopped has a `tool_use` line and a `tool_result` line, and no audit line. | H6, H8, H14 | `test/acceptance/m3/clients/hermes/client.json:33` (`calls.bridge`: no stream line has the name `tool_call`, so the key is not used; the prefix `mcp__lba__` finds the calls); a reader that counts refused deferred calls from the stream finds none (`test/gate/clientrun/evidence.go:342`). |
| The first stream line has an empty `model` when the model comes from `config.yaml`, and each first line has an empty `session_id`. `hermes --version` prints `Hermes Agent vunknown (2026.9.24)` for the build from the archive, and the `clientInfo` version is `unknown`. | H1, H2, H3 | `test/acceptance/m3/clients/hermes/client.json:26` (`version`): the text names no revision, so `client_version` of a record cannot prove `ae2a81c`; `test/acceptance/M3.md:35`. |
| Confirmed with no change: the served line `Chat completion: model=([^,]+),`, the request line `Chat completion request received: model=`, the refusal line `POST /v1/chat/completions → ([0-9]{3}): `, the prompt size `Chat completion: model=.*, prompt: ([0-9]+)`, the stop command `hermes gateway stop -y`, the dump switch `HERMES_DUMP_REQUESTS`, and the key variable `OPENROUTER_API_KEY`. | H7, H12, H13, H14, H16 | `test/acceptance/m3/clients/hermes/client.json:5`, `:18-19`, `:22`, `:27`, `:29`, `:37`: no change. |

## Claude Code

### Phase V (the tart VM, ruling R28) and step R1 (the remote Mac)

By the ruling of the person of 2026-11-26 (R28, #384, epic #371), this section was first written in the tart VM, which cannot reach oMLX and runs no client with a model (plan D13). In Phase V each block had the facts that a doc read, a code read, or a VM run with no model request can give, and each part that needs a model, oMLX, or the remote Mac named the command of step R1. Step R1 ran these commands on the remote Mac on 2026-12-01, from 16:52Z to 17:04Z, with Claude Code 2.1.333, and each block now has its live result. The lines of Phase V stay in a block where they explain the live result or give a fact that R1 did not measure again; each such line names its run (p1 to p10) or its source. Step R2 fixes each reader that a different value breaks (the table at the end of this section).

The kinds of this section:

- `live`: a run of step R1 on the remote Mac, 2026-12-01.
- `vendor documents`: a page of the vendor documents, with its URL, read on 2026-11-26.
- `code read`: a read of the oMLX 0.8.3 source in the venv of the remote Mac, of the LBA tree, or of the Go SDK.
- `VM, no model`: a `claude` run of Phase V in the VM that could not send a request (see "The no-request guard" below), with Claude Code 2.1.332.

Two results of step R1 need an answer of the person before step R2: the run with a new home folder has no credential, and no credential variable is set on the remote Mac (K14), so the cell `claude-sonnet` of the runner cannot run yet; and the local model is `Inkling-2-Mini-oQ4e-mtp` (the ruling of 2026-12-01 at the head of this file), for which K12 gives the result "possible". Step R1, part 2 (2026-12-01): the person answered "claude is alrady logged in (use cli not api)" (A2, #384, 17:52Z), and K14 measured that form; its first request differs from a run in a new home by the email block of the login, so the person chooses the form of the cell `claude-sonnet` (K14).

### Versions and machine

- Claude Code in Phase V: 2.1.332 in the VM and on the remote Mac (the issue names 2.1.331). The two binaries were the same file: `shasum -a 256` gives `5b8214f8f082f3187420b27b4063b9b4f4d9412cd66ea436d6d1966ad582700f` for `/Users/admin/.local/share/claude/versions/2.1.332` (VM) and for `/Users/cleo/.local/share/claude/versions/2.1.332` (remote Mac, through the share).
- Claude Code in step R1: 2.1.333 on the remote Mac (`claude --version` on 2026-12-01; `~/.local/bin/claude` points to `/Users/cleo/.local/share/claude/versions/2.1.333`, sha256 `f6e6e83714cb7d73c65e2235e1df6a008f44e4668b3cfecc1dea9631c8159d12`). So the version moved one step after Phase V. Each run of step R1 has `DISABLE_AUTOUPDATER=1`, and the shell of Phase R has it too (#384, R0). A fact of a VM run is a fact of 2.1.332; each block says which facts R1 measured again with 2.1.333.
- oMLX 0.8.3 (`omlx/_version.py`; the issue names 0.8.0), read in `/Users/cleo/.local/share/omlx/venv/lib/python3.12/site-packages/omlx/`. Paths below are relative to that `omlx/` folder. In step R1 it served `Inkling-2-Mini-oQ4e-mtp`.
- lba: in Phase V the tagged build of `make gate-lba` at 534d565; in step R1 the tagged build at 8e52a83 (the tip of `project/13`), `test/gate/bin/lba` of the worktree of the issue, written as `<worktree>` below.
- Dates: Phase V, 2026-11-26, the VM runs from 13:07Z to 13:21Z. Step R1, 2026-12-01, the runs from 16:52Z to 17:04Z, on the remote Mac (macOS 27.0.1, Apple M5 Pro, 64 GB).

### The Phase V setup (VM)

`$VSPIKE` is a scratch folder of the VM on local disk. `$VROOT` is `/private/tmp/claude-501/k349`: the lba root must be short, because a socket path holds at most 103 bytes (`internal/paths/paths.go:27`) and the daemon puts its socket at `$LBA_TEST_ROOT/state/sock/<pid>.sock`.

The tee script `$VSPIKE/tee-lba.sh` is the one of #348:

```sh
#!/bin/sh
# usage in lba.mcp.json: "command": "$SPIKE/tee-lba.sh"
tee -a "$SPIKE_IN_LOG" | "$LBA_BIN" mcp "$@" | tee -a "$SPIKE_OUT_LOG"
```

`$VSPIKE/lba.mcp.json` is the config of the issue, with the VM paths:

```json
{"mcpServers": {"lba": {
  "command": "$VSPIKE/tee-lba.sh",
  "args": [],
  "env": {
    "LBA_BIN": "<worktree>/test/gate/bin/lba",
    "LBA_TEST_ROOT": "$VROOT/root-cc",
    "LBA_TEST_CHROME_HOME": "",
    "SPIKE_IN_LOG": "$VSPIKE/cc-in.jsonl",
    "SPIKE_OUT_LOG": "$VSPIKE/cc-out.jsonl"
  }}}}
```

### The no-request guard

Each `claude` run of Phase V ran under all of these, so that no request could leave the VM and no model could get one:

1. `sandbox-exec -f $VSPIKE/nonet.sb`, a sandbox that denies each outbound connection that is not to localhost or to a Unix socket:
   ```
   (version 1)
   (allow default)
   (deny network-outbound)
   (allow network-outbound (remote ip "localhost:*"))
   (allow network-outbound (remote unix-socket))
   ```
   Check: `sandbox-exec -f nonet.sb /usr/bin/curl -sS -m 5 -o /dev/null -w '%{http_code}\n' https://api.anthropic.com/` gives `curl: (7) Failed to connect to api.anthropic.com port 443 after 2 ms: Couldn't connect to server` and exit 7. The same `curl` with no sandbox gives `404` and exit 0.
2. `ANTHROPIC_BASE_URL=http://127.0.0.1:9`, a closed port: `curl -sS -m 3 http://127.0.0.1:9/` gives `Failed to connect to 127.0.0.1 port 9 after 0 ms` and exit 7. A connection to it fails before a byte of a request is sent.
3. `CLAUDE_CONFIG_DIR` set to a new, empty folder for each run, so the run has no login of its own (K14), and `env -i` with a fixed set of variables, so no variable of the shell that ran the probe reaches the run.

The form of each Phase V run (only the extra variables, the model, and `--tools` change):

```sh
cd "$VSPIKE" && env -i HOME="$HOME" USER="$USER" LOGNAME="$USER" SHELL=/bin/zsh \
  LANG=en_US.UTF-8 TMPDIR="$TMPDIR" PATH="$HOME/.local/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
  CLAUDE_CONFIG_DIR="$VSPIKE/cc-home-<run>" ANTHROPIC_BASE_URL=http://127.0.0.1:9 \
  CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_AUTOUPDATER=1 <extra variables> \
  sandbox-exec -f "$VSPIKE/nonet.sb" claude -p "<prompt>" \
  --mcp-config "$VSPIKE/lba.mcp.json" --strict-mcp-config \
  --allowedTools "mcp__lba__*" --tools "<tools>" --no-chrome \
  --model <model> \
  --output-format stream-json --verbose --no-session-persistence \
  --debug-file "$VSPIKE/<run>-debug.log" \
  < /dev/null > "$VSPIKE/<run>.jsonl" 2> "$VSPIKE/<run>.err"
```

The runs:

| Run | Extra variables | `--model` | `--tools` | How it ended (last line of the stream) |
|---|---|---|---|---|
| p1 | none | `claude-sonnet-5-5` | `""` | `"result":"Not logged in · Please run /login"`, `"duration_api_ms":0` |
| p3 | `ANTHROPIC_API_KEY="$PH"` and the body capture (K16) | `claude-sonnet-5-5` | `""` | `API Error: Connection refused — a firewall or proxy may be blocking it (ECONNREFUSED)` |
| p4 | as p3 | `claude-sonnet-5-5` | `ToolSearch` | as p3 |
| p5 | `ANTHROPIC_AUTH_TOKEN="$PH" ANTHROPIC_API_KEY= ANTHROPIC_MODEL=Qwen3.8-27B-MLX-4bit API_TIMEOUT_MS=3000000 CLAUDE_CODE_MAX_CONTEXT_TOKENS=262144 CLAUDE_CODE_ATTRIBUTION_HEADER=0 CLAUDE_CODE_AUTO_MODE_SERVER=0` (a part of the oMLX form of K12), and the body capture | `Qwen3.8-27B-MLX-4bit` | `""` | as p3 |
| p6 | as p5 | `Qwen3.8-27B-MLX-4bit` | `ToolSearch` | as p3 |
| p7 | `ANTHROPIC_API_KEY="$PH"`, SIGTERM at 10 s (K11) | `claude-sonnet-5-5` | `""` | no result line: the run ended on the signal |
| p8 | none, and `--max-turns 1` (K4) | `claude-sonnet-5-5` | `""` | as p1 |
| p9 | none; only `claude -p "x" --no-such-flag-k4` (K4) | none | none | `Error: unknown option '--no-such-flag-k4'`, exit 1, before the start |
| p10 | none, and the config `fake.mcp.json` of K6 in place of `lba.mcp.json` | `claude-sonnet-5-5` | `""` | as p1 |

There is no p2. `$PH` is a literal text: `placeholder-not-a-key` in p3, p4, and p7, and `placeholder-not-a-token` in p5 and p6. It is no credential: it only lets the client build a request, so that the body capture of K16 has a body. The capture of p3 to p6 adds `CLAUDE_CODE_MAX_RETRIES=0 CLAUDE_CODE_ENABLE_TELEMETRY=1 OTEL_LOGS_EXPORTER=otlp OTEL_EXPORTER_OTLP_PROTOCOL=http/json OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 OTEL_LOG_RAW_API_BODIES=file:$VSPIKE/bodies-<run>`. The OTLP endpoint is the same closed port.

A fact of p1 to p10 is a fact of the client before its first model request: the start, the MCP link, the tool list, the request body, the signal handling. A fact that needs an answer of a model (a tool call, a tool result, a denial, the served model, the token counts) is from step R1.

### The base command of R1 (remote Mac)

The base command of the issue, with three changes. (1) `< /dev/null`: without it, a `-p` run that has no stdin from a pipe waits 3 s and warns on stderr (p1). (2) `clean` (the helper of "Setup for step R1" in the section `## Hermes`): the shell of step R1 was a Claude Code session, and `clean` keeps its `CLAUDE_*` variables and the hosted key of Hermes out of the run. (3) `--debug-file`, for the lines of K10 and K11. 2.1.333 takes each flag of the command.

```sh
SPIKE=/Users/cleo/lba-m3-spike
K2P="Call the tool browser_status of the server lba one time. Then reply with the code of its result."
cd $SPIKE && clean env <extra variables> claude -p "<prompt>" \
  --mcp-config $SPIKE/lba.mcp.json --strict-mcp-config \
  --allowedTools "mcp__lba__*" --tools "" --no-chrome \
  --model claude-sonnet-5-5 \
  --output-format stream-json --verbose --no-session-persistence --debug-file $SPIKE/<run>-debug.log \
  < /dev/null > $SPIKE/<run>.jsonl 2> $SPIKE/<run>.err; echo exit=$?
```

`$SPIKE/lba.mcp.json` is the config of the issue, with `LBA_BIN` `<worktree>/test/gate/bin/lba`. Before each run of R1, `rm -rf $SPIKE/root-cc` and the two tee logs emptied (`: > $SPIKE/cc-in.jsonl; : > $SPIKE/cc-out.jsonl`), so each run has its own audit file and tee logs; after the run they were copied to `$SPIKE/<run>.audit.jsonl`, `$SPIKE/<run>.cc-in.jsonl`, and `$SPIKE/<run>.cc-out.jsonl`. The K2 prompt is `$K2P`.

The home of a run. The base command sets no `CLAUDE_CONFIG_DIR`, so a hosted run of R1 uses the home of the person, `~/.claude`, with its login (K1, K14). That home reaches the run: the first stream line of K2 lists 36 skills and 7 plugins of the person, the hook `UserPromptSubmit` of `~/.claude/settings.json` runs, and the settings give `effort` `high` for `claude-sonnet-5-5` (K15). The settings name the model `fable`, so each run passes `--model`. The tool list of the model is not changed by the home: 13 LBA tools (K2). A run with a new home (the form of the runner, #352) is in K14.

The body capture of K16 adds these variables to a run (`<extra variables>`); the OTLP endpoint is a closed port, so no log event leaves the Mac:

```sh
CLAUDE_CODE_ENABLE_TELEMETRY=1 OTEL_LOGS_EXPORTER=otlp OTEL_EXPORTER_OTLP_PROTOCOL=http/json OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 OTEL_LOG_RAW_API_BODIES=file:$SPIKE/bodies-<run>
```

### K1. The version of Claude Code, and where the credential of the hosted model comes from.
Result: live. The version is 2.1.333 on the remote Mac on 2026-12-01 (Phase V: 2.1.332; the issue names 2.1.331). The credential of the hosted model in the base command is the login of the person in the home `~/.claude`: a subscription login in the macOS Keychain entry `Claude Code-credentials`. `apiKeySource` of the first stream line is `"none"` with that login, and the run works. So `apiKeySource` does not show a login: it is also `"none"` for a new, empty home with no login (K14, `Not logged in`), and `"ANTHROPIC_API_KEY"` only with that variable (p3, VM). The file `~/.claude/.credentials.json` exists on the remote Mac, but it is not the login in use: its `expiresAt` was 5 days in the past on 2026-12-01 (only that field was read). The settings of the remote Mac name the model `fable` on 2026-12-01 (Phase V read `opus`), so each run passes `--model`.
Kind: live; VM, no model (p1, p3, p5).
Date, versions: 2026-12-01 (step R1, 16:52Z), Claude Code 2.1.333, lba 8e52a83; the VM runs: 2026-11-26, Claude Code 2.1.332.
Command:
```sh
claude --version
shasum -a 256 /Users/admin/.local/share/claude/versions/2.1.332 "/Volumes/My Shared Files/cleo/.local/share/claude/versions/2.1.332"
head -1 $VSPIKE/p1.jsonl | jq -c '{apiKeySource, model, claude_code_version}'   # and p3, p5
python3 -c "import json; print(json.load(open('/Volumes/My Shared Files/cleo/.claude/settings.json'))['model'])"
# R1, 2026-12-01, remote Mac, after the K2 run:
claude --version; head -1 $SPIKE/k2.jsonl | jq -c '{apiKeySource, model, claude_code_version}'
python3 -c "import json; print(json.load(open('/Users/cleo/.claude/settings.json'))['model'])"
security find-generic-password -s "Claude Code-credentials" | grep -E '"svce"|"mdat"'     # the attributes of the entry only, never the secret
python3 -c "import json,time; print(round((json.load(open('/Users/cleo/.claude/.credentials.json'))['claudeAiOauth']['expiresAt']/1000-time.time())/86400,1), 'days')"
```
Output (cut to the lines that prove the result):
```
2.1.332 (Claude Code)
5b8214f8f082f3187420b27b4063b9b4f4d9412cd66ea436d6d1966ad582700f  /Users/admin/.local/share/claude/versions/2.1.332
5b8214f8f082f3187420b27b4063b9b4f4d9412cd66ea436d6d1966ad582700f  /Volumes/My Shared Files/cleo/.local/share/claude/versions/2.1.332
p1: {"apiKeySource":"none","model":"claude-sonnet-5-5","claude_code_version":"2.1.332"}
p3: {"apiKeySource":"ANTHROPIC_API_KEY","model":"claude-sonnet-5-5","claude_code_version":"2.1.332"}
p5: {"apiKeySource":"none","model":"Qwen3.8-27B-MLX-4bit","claude_code_version":"2.1.332"}
opus
R1: 2.1.333 (Claude Code)
R1, k2: {"apiKeySource":"none","model":"claude-sonnet-5-5","claude_code_version":"2.1.333"}
R1: fable
R1:     "mdat"<timedate>=0x32303236313132363030333334365A00  "20261126003346Z\000"
R1:     "svce"<blob>="Claude Code-credentials"
R1: -5.4 days   (the expiresAt of the file .credentials.json)
```

### K2. The headless run with LBA as the only MCP server and one tool call, and the tools that the model gets.
Result: live. The base command with the K2 prompt ended with exit 0 after 6 s and 2 turns, and `$SPIKE/root-cc/state/audit.jsonl` has one `start` line and one `end` line of `browser_status`, with the code `no_browser` and the client `claude-code`. The first stream line lists exactly the 13 LBA tools as `mcp__lba__<tool>` and the server `lba` as `connected`. It lists no `Bash`, no `WebFetch`, no `ToolSearch`, and no `mcp__claude-in-chrome__` tool, though the home of the person has 7 plugins. `lba mcp` answered `tools/list` with the same 13 names (the tee log). The first request body has 15 tool entries: the 13 LBA tools with their full schemas, `DeferredToolPlaceholder` with `defer_loading`, and `advisor` (`{"type":"advisor_20260301","name":"advisor","model":"claude-opus-5-5","defer_loading":true}`, a tool entry of the endpoint that 2.1.333 adds with the login of the person; the body of p3 in the VM had 14). `--verbose` is needed with `stream-json` and `-p` as the issue says from general knowledge; R1 did not try the form without it.
Kind: live.
Date, versions: 2026-12-01 (step R1, 16:52Z), Claude Code 2.1.333, lba 8e52a83, model `claude-sonnet-5-5` (hosted).
Command:
```sh
head -1 $VSPIKE/p1.jsonl | jq -c '{tools, mcp_servers}'
jq -c 'select(.result.tools) | [.result.tools[].name]' $VSPIKE/cc-out.jsonl
wc -c < $VROOT/root-cc/state/audit.jsonl
# R1, 2026-12-01, remote Mac: the base command with the K2 prompt and the body capture of K16, > $SPIKE/k2.jsonl, then
grep '"tool":"browser_status"' $SPIKE/root-cc/state/audit.jsonl
head -1 $SPIKE/k2.jsonl | jq -c '{tools, mcp_servers}'
jq -c 'select(.result.tools) | [.result.tools[].name]' $SPIKE/cc-out.jsonl
tail -1 $SPIKE/k2.jsonl | jq -c '{subtype, is_error, num_turns, terminal_reason, duration_ms}'
f="$SPIKE/bodies-k2/$(jq -r '.request_file|split("/")|last' $SPIKE/bodies-k2/index.jsonl | head -1)"; jq -c '[.tools[] | .name + (if .defer_loading then "(defer)" else "" end)]' $f
```
Output (cut to the lines that prove the result):
```
{"tools":["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","mcp__lba__wait_for"],"mcp_servers":[{"name":"lba","status":"connected","source":"dynamic"}]}
["act","browser_launch","browser_status","find","hand_over","navigate","page_text","read_page","tab_add","tab_close","tab_list","tab_open","wait_for"]
0
R1: exit=0   (start 2026-12-01T16:52:35Z, end 16:52:41Z)
R1, audit.jsonl: {"event":"start","ts":1796143957.117,"id":"GPH5IW77B2CWB3SBM3GKFI7P4F","client":"claude-code","client_path":"/bin/bash","tool":"browser_status","url":"","args":{}}
R1, audit.jsonl: {"event":"end","ts":1796143957.52,"id":"GPH5IW77B2CWB3SBM3GKFI7P4F","client":"claude-code","client_path":"/bin/bash","tool":"browser_status","url":"","ms":402,"code":"no_browser","method":"","masked":false,"cdp":null,"user_policy":"none","organization_policy":"none",...}
R1, k2.jsonl line 1: {"tools":["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","mcp__lba__wait_for"],"mcp_servers":[{"name":"lba","status":"connected","source":"dynamic"}]}
R1, cc-out.jsonl: ["act","browser_launch","browser_status","find","hand_over","navigate","page_text","read_page","tab_add","tab_close","tab_list","tab_open","wait_for"]
R1, k2.jsonl last line: {"subtype":"success","is_error":false,"num_turns":2,"terminal_reason":"completed","duration_ms":4308}
R1, the first request body: ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for","advisor(defer)"]
(the lines above this block of R1 lines are of p1, VM, 2.1.332)
```

### K3. The allowed tools pattern for the whole server: `mcp__lba__*` or `mcp__lba`.
Result: live. Both forms give no denial: with `--allowedTools "mcp__lba__*"` and with `--allowedTools "mcp__lba"` the call of `browser_status` ran, and `permission_denials` of the last line is `[]`. With no `--allowedTools` the call is denied: `permission_denials` names the tool, the model gets a tool result with `is_error` `true` and the text "Claude requested permissions to use mcp__lba__browser_status, but you haven't granted it yet.", and the audit file has no line. So the pattern that gives no denial is either of the two, and the templates of #352 keep `mcp__lba__*`, the wildcard form that the vendor documents name as the safe one ("A `<server>` that contains `__` or ends in `_`: write the wildcard form"; https://code.claude.com/docs/en/permissions, read 2026-11-26).
Kind: live; vendor documents.
Date, versions: 2026-12-01 (step R1, 16:52Z and 16:53Z), Claude Code 2.1.333, lba 8e52a83, model `claude-sonnet-5-5` (hosted).
Command:
```sh
tail -1 $VSPIKE/p1.jsonl | jq -c '{permission_denials}'
# R1, 2026-12-01, remote Mac: the base command with the K2 prompt, three times:
#   --allowedTools "mcp__lba__*"  > $SPIKE/k3-star.jsonl     (the K2 run: k3-star.jsonl is a copy of k2.jsonl)
#   --allowedTools "mcp__lba"     > $SPIKE/k3-server.jsonl
#   no --allowedTools             > $SPIKE/k3-none.jsonl
for f in k3-star k3-server k3-none; do echo "$f $(tail -1 $SPIKE/$f.jsonl | jq -c .permission_denials)"; done
jq -c 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | {is_error, content}' $SPIKE/k3-none.jsonl
jq -r '.event + ":" + (.code // "")' $SPIKE/k3-server.audit.jsonl; wc -c < $SPIKE/k3-none.audit.jsonl; jq -r '.method' $SPIKE/k3-none.cc-in.jsonl | tr '\n' ' '
```
Output (cut to the lines that prove the result):
```
{"permission_denials":[]}   (p1, VM: no tool call in that run)
R1: k3-star []
R1: k3-server []
R1: k3-none [{"tool_name":"mcp__lba__browser_status","tool_use_id":"toolu_01M3eQkmiYtA2mFV8SEjfMca","tool_input":{}}]
R1, k3-none: {"is_error":true,"content":"Claude requested permissions to use mcp__lba__browser_status, but you haven't granted it yet."}
R1, k3-server: start: and end:no_browser; k3-none: 0 (the bytes of its audit file), and its tee log has server/discover and tools/list and no tools/call
```

### K4. Does 2.1.333 take `--max-turns`?
Result: live: accepted, the run stopped after 1 turn. `claude --help` has no `--max-turns` (count 0, also in 2.1.333), and the parser takes the flag. With `--max-turns 1` and a prompt that needs two calls, the model made one call of `browser_status` (one `start` line in the audit file), and the run ended with exit 1 and the last line `"subtype":"error_max_turns"`, `"terminal_reason":"max_turns"`, `"is_error":true`, and `"num_turns":2`. So the turn count of the limit is the count of model turns, and `num_turns` of the stopped run is one more than the limit. The vendor documents: "`--max-turns` | Limit the number of agentic turns (print mode only). No limit by default." (https://code.claude.com/docs/en/cli-reference, read 2026-11-26). An unknown flag ends a run at once with `Error: unknown option` (p9).
Kind: live; vendor documents.
Date, versions: 2026-12-01 (step R1, 16:53Z), Claude Code 2.1.333, lba 8e52a83, model `claude-sonnet-5-5` (hosted).
Command:
```sh
claude --help | grep -c -- --max-turns
# p8: the no-request form with --max-turns 1; then the same form with --no-such-flag-k4
tail -1 $VSPIKE/p8.jsonl | jq -c '{type, subtype, num_turns, result}'
# R1, 2026-12-01, remote Mac: a new $SPIKE/root-cc and empty tee logs, then the base command with --max-turns 1 and the prompt
# "Call the tool browser_status of the server lba two times, one call after the other. Then reply with the code of the last result."
#   > $SPIKE/k4.jsonl; echo exit=$?
clean claude --help | grep -c -- --max-turns
tail -1 $SPIKE/k4.jsonl | jq -c '{subtype, num_turns, terminal_reason, is_error}'
jq -c 'select(.event=="start" and .tool=="browser_status")' $SPIKE/root-cc/state/audit.jsonl | wc -l   # an audit line has "event", not "phase" (internal/audit/audit.go)
```
Output (cut to the lines that prove the result):
```
0
p8: {"type":"result","subtype":"success","num_turns":1,"result":"Not logged in · Please run /login"}
--no-such-flag-k4: Error: unknown option '--no-such-flag-k4'   exit=1
R1: 0   (the count in claude --help of 2.1.333)
R1: exit=1   (start 2026-12-01T16:53:37Z, end 16:53:41Z)
R1: {"subtype":"error_max_turns","num_turns":2,"terminal_reason":"max_turns","is_error":true}
R1: 1   (the start lines of browser_status)
```

### K5. The output format that counts turns and tokens.
Result: live. The last line has `"type":"result"`. Its keys in 2.1.333 (k2): the 23 keys of p1 (`api_error_status`, `duration_api_ms`, `duration_ms`, `fast_mode_disabled_reason`, `fast_mode_state`, `is_error`, `modelUsage`, `model_usage_since_last_result`, `num_turns`, `permission_denials`, `queued_turn_count`, `result`, `result_index`, `safety_stops`, `session_id`, `stop_reason`, `subagent_stats`, `subtype`, `terminal_reason`, `total_cost_usd`, `type`, `usage`, `uuid`) and 6 more: `credential_expires_at`, `first_content_frame_ms`, `time_to_request_ms`, `ttft_ms`, `ttft_stream_ms`, `written_at`. The turns: `num_turns`. The tokens: `usage.input_tokens`, `usage.output_tokens`, `usage.cache_creation_input_tokens`, `usage.cache_read_input_tokens`, and `modelUsage` by model. The time: `duration_ms`, and `duration_api_ms` for the model part. The lines of one run:

- A tool call: a `content` item `{"type":"tool_use","id","name","input","caller"}` of a line with `"type":"assistant"`.
- A tool result: a `content` item `{"type":"tool_result","content","is_error","tool_use_id"}` of a line with `"type":"user"`. The key `content` has the text of the result, as a string for an LBA result (for `test/fakeserver` it was a list of text blocks, K6).
- A call that the client refused: the same `tool_use` item, and a `tool_result` item with `"is_error":true` whose `content` is the text of the client. Two forms were met: no permission, "Claude requested permissions to use mcp__lba__browser_status, but you haven't granted it yet." with an entry in `permission_denials` of the last line (K3); and an input that is no JSON, `<tool_use_error>InputValidationError: mcp__lba__read_page was called with input that could not be parsed as JSON. ...` with `"input":{"__unparsedToolInput":{...}}` in the `tool_use` item (K9). In both the audit file has no line.
- The input tokens of one model request: `message.usage.input_tokens` of an `assistant` line, with `message.usage.cache_creation_input_tokens` and `message.usage.cache_read_input_tokens`. On the hosted endpoint the prompt of a request is the sum of the three (k2: 2 + 7060 + 0, then 2 + 90 + 7060). On oMLX the three are 0, `null`, and `null` in each `assistant` line (K12), so they are no source there.
- Other line types of 2.1.333: `{"type":"rate_limit_event"}` (hosted, one for each run that got an answer), `{"type":"system","subtype":"thinking_tokens"}` (12 lines in the K12 run on oMLX, and 2 in the hosted K11 run), and `{"type":"system","subtype":"api_retry"}` with `attempt`, `max_retries`, `retry_delay_ms`, `error_status`, `error` (p7, VM). A run that ends on an API error has `terminal_reason` `"api_error"` and `is_error` `true` (K13).

Kind: live; VM, no model (p7).
Date, versions: 2026-12-01 (step R1, 16:52Z to 16:54Z), Claude Code 2.1.333, model `claude-sonnet-5-5` (hosted).
Command:
```sh
tail -1 $VSPIKE/p1.jsonl | jq -c 'keys'
sed -n 2p $VSPIKE/p1.jsonl | jq -c '.message.usage | keys'
sed -n 2p $VSPIKE/p7.jsonl | jq -c 'del(.session_id, .uuid)'
# R1, 2026-12-01, remote Mac, from k2.jsonl, k3-none.jsonl, and k9-type.jsonl:
tail -1 $SPIKE/k2.jsonl | jq -c 'keys | length'; jq -r '.type + "/" + (.subtype // "")' $SPIKE/k2.jsonl | uniq -c
jq -c 'select(.type=="assistant") | .message.content[] | select(.type=="tool_use")' $SPIKE/k2.jsonl | head -1
jq -c 'select(.type=="user") | .message.content[] | select(.type=="tool_result")' $SPIKE/k2.jsonl | head -1
jq -c 'select(.type=="assistant") | .message.usage | {input_tokens, cache_creation_input_tokens, cache_read_input_tokens, output_tokens}' $SPIKE/k2.jsonl
tail -1 $SPIKE/k2.jsonl | jq -c '{num_turns, duration_ms, duration_api_ms, usage: (.usage|{input_tokens, output_tokens, cache_creation_input_tokens, cache_read_input_tokens})}'
jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use") | {name, input}' $SPIKE/k9-type.jsonl | head -1
```
Output (cut to the lines that prove the result):
```
["api_error_status","duration_api_ms","duration_ms","fast_mode_disabled_reason","fast_mode_state","is_error","modelUsage","model_usage_since_last_result","num_turns","permission_denials","queued_turn_count","result","result_index","safety_stops","session_id","stop_reason","subagent_stats","subtype","terminal_reason","total_cost_usd","type","usage","uuid"]
["cache_creation","cache_creation_input_tokens","cache_read_input_tokens","fallback_credit","inference_geo","input_tokens","iterations","output_tokens","output_tokens_details","server_tool_use","service_tier","speed"]
{"type":"system","subtype":"api_retry","attempt":1,"max_retries":10,"retry_delay_ms":611,"error_status":null,"error":"unknown"}
R1: 29   (the keys of the result line of k2)
R1, the line types of k2:    1 system/init,    1 assistant/,    1 rate_limit_event/,    1 user/,    1 assistant/,    1 result/success
R1: {"type":"tool_use","id":"toolu_01TupXmiGSzmCkRwcsN3FtPY","name":"mcp__lba__browser_status","input":{},"caller":{"type":"direct"}}
R1: {"type":"tool_result","content":"{\"events\":[],\"code\":\"no_browser\",\"message\":\"no browser connected\",\"fix\":\"Call browser_launch.\",\"source\":\"builtin\"}","is_error":true,"tool_use_id":"toolu_01TupXmiGSzmCkRwcsN3FtPY"}
R1: {"input_tokens":2,"cache_creation_input_tokens":7060,"cache_read_input_tokens":0,"output_tokens":24}
R1: {"input_tokens":2,"cache_creation_input_tokens":90,"cache_read_input_tokens":7060,"output_tokens":42}
R1: {"num_turns":2,"duration_ms":4308,"duration_api_ms":3803,"usage":{"input_tokens":4,"output_tokens":76,"cache_creation_input_tokens":7150,"cache_read_input_tokens":7060}}
R1, k9-type: {"name":"mcp__lba__read_page","input":{"__unparsedToolInput":{"raw":"{\"tab_id\": 1, \"filter\": \"interactive\", \"max_items\": ten}","len":56}}}
```

### K6. The MCP time limits, and the move of a long call to the background.
Result: live for the two questions of the issue; the four values of record are from the vendor documents and the binary. (1) The move to the background: in a `-p` run a call of 150 s stayed in front. With the default and with `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0` the run waited for the call, got its whole result after 150 s, and ended after 153 s and 154 s. So the call did not leave the front in either setting, as the vendor documents say for a run that is not interactive. (2) The time limit of one call: both forms work. With `MCP_TOOL_TIMEOUT=10000` in the environment, and with `"timeout": 10000` in the server entry and no variable, a call of `slow` with `ms` 20000 ended after about 10 seconds: the model got the tool result `MCP server "fake" tool "slow" timed out after 10s` with `is_error` `true`, and each run ended after 15 s. Claude Code connected to `test/fakeserver` in each run. The tool `slow` sends no progress, so these runs do not show whether a progress notification extends `MCP_TOOL_TIMEOUT`; the documents say that it does not extend the `timeout` key. So the form of `tool_timeout_s` in the template of #360 (`MCP_TOOL_TIMEOUT`) is proved for a silent call. The values of record:

| Variable | Default | Meaning (vendor documents) |
|---|---|---|
| `MCP_TIMEOUT` | 30000 ms | "Timeout in milliseconds for MCP server startup (default: 30000, or 30 seconds)". The p1 debug log has `MCP server "lba": Starting connection with timeout of 30000ms`. |
| `MCP_TOOL_TIMEOUT` | 100000000 ms, about 28 hours | "Timeout in milliseconds for MCP tool execution (default: 100000000, about 28 hours). ... Stdio and WebSocket servers have no per-request timer. A per-server `timeout` field in `.mcp.json` overrides this for that server." |
| `CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT` | 1800000 ms for a stdio server (300000 for a network server) | "When a stdio, HTTP, SSE, WebSocket, or claude.ai connector MCP server sends no response and no progress notification for this long, the tool call aborts with an error instead of waiting for the overall `MCP_TOOL_TIMEOUT`. ... Set to `0` to disable the idle check. ... the value is capped at the effective `MCP_TOOL_TIMEOUT`. A per-server `timeout` in `.mcp.json` of at least 1000 raises that server's idle window to at least the `timeout` value." |
| `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS` | 120000 ms | "Elapsed time in milliseconds before a still-running MCP tool call moves to a background task (default: 120000, or 2 minutes). Set to `0` to turn automatic backgrounding off." |

Source: https://code.claude.com/docs/en/env-vars, read 2026-11-26, and https://code.claude.com/docs/en/mcp ("Automatic backgrounding of long tool calls", "Time limits on MCP tool calls"), read 2026-11-26.

Two lens expectations differ from the documents:

- The background move does not happen in a `-p` run. The mcp page: "Some calls never move to the background: ... Calls in non-interactive mode, unless `CLAUDE_AUTO_BACKGROUND_TASKS` is set to `1`, since a one-shot run can end before the result arrives". The lens said that a call that runs past 120,000 ms moves to a background task and that a `-p` run does not wait for it. R1 agrees with the documents (k6-default).
- Claude Code reads the `timeout` key of a server entry (R1: k6-key). The mcp page: "Per server: add a `timeout` field in milliseconds to that server's configuration entry ... The per-server `timeout` is a hard wall-clock limit per tool call, and progress notifications from the server don't extend it. Values below 1000 are ignored and fall through to `MCP_TOOL_TIMEOUT`". The 2.1.332 binary has the same text as the help of the key: "Per-server tool-call timeout in milliseconds. Overrides the MCP_TOOL_TIMEOUT environment variable for this server. Hard wall-clock limit per call; progress notifications do not extend it." The two forms may not be the same for lba. The documents say that progress notifications do not extend the per-server `timeout`; for `MCP_TOOL_TIMEOUT` they do not say, and they say that a progress notification resets the idle check, which is capped at `MCP_TOOL_TIMEOUT`. lba sends progress every 5 s while a prompt is open, when the client gave a progress token (D9 of `docs/M2.2_PROJECT_PLAN.md`), and Claude Code gives one (K7). So for a call of lba that waits on a prompt, only the per-server `timeout` key is documented as a hard limit. The tool `slow` of `test/fakeserver` sends no progress, so the runs k6-env and k6-key show no difference between the two forms.

The two limits of the spec note (`BROWSER_AGENT_SPEC.md:116`, "The 28-hour number above and the 1800-second idle limit are not reconciled") are reconciled by these documents: 28 hours is the wall-clock limit of a call, and 1800 s is the idle limit of a stdio server, which a response or a progress notification resets. The message of the binary for the idle limit: "aborting: no response or progress notification for ...s (idle timeout ...s; aborting. If this server is configured in your MCP settings, set a per-server "timeout" (ms) to allow longer silent runs for just this server; otherwise set CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT (ms) globally (0 disables)". So K6 disagrees with the spec note. Step R1 changes no spec line (the rule of step R1): the correction sentence is for step R2. The proposed sentence: "Correction of 2026-12-01 (M3 spike K6, Claude Code 2.1.333): the two limits are reconciled. `MCP_TOOL_TIMEOUT` (default 100,000,000 ms, about 28 hours) is the wall-clock limit of one call, and `CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT` (default 1,800,000 ms for a stdio server) ends a call that sends no response and no progress notification for that long; a progress notification resets the idle limit and does not extend the wall-clock limit." R1 measured neither default (a call of 28 hours or a silent call of 1,800 s is out of the scope of a spike), so the sentence rests on the documents and on the two runs with a limit of 10 s.

Claude Code connects to `test/fakeserver` (p10, and each k6 run of R1): it falls back to the `initialize` handshake, and the first stream line lists its seven tools.
Kind: live (the four runs); vendor documents (the four values); code read (the binary); VM, no model (p1, p10).
Date, versions: 2026-12-01 (step R1, 16:55Z to 17:01Z), Claude Code 2.1.333, model `claude-sonnet-5-5` (hosted); the documents and the VM runs: 2026-11-26, Claude Code 2.1.332.
Command:
```sh
grep 'Starting connection with timeout' $VSPIKE/p1-debug.log
head -1 $VSPIKE/p10.jsonl | jq -c '{tools, mcp_servers}'
grep 'MCP server "fake"' $VSPIKE/p10-debug.log | grep -o 'protocolEra":"[a-z]*'
# R1, 2026-12-01, remote Mac. The fake server and two configs:
#   go -C "$REPO" build -o $SPIKE/fakeserver ./test/fakeserver
#   $SPIKE/fake.mcp.json:         {"mcpServers": {"fake": {"command": "/Users/cleo/lba-m3-spike/fakeserver", "args": []}}}
#   $SPIKE/fake-timeout.mcp.json: {"mcpServers": {"fake": {"command": "/Users/cleo/lba-m3-spike/fakeserver", "args": [], "timeout": 10000}}}
# Each run: the base command with --mcp-config $SPIKE/<config> --allowedTools "mcp__fake__*", and `date +%s` before and after.
#   k6-default:  fake.mcp.json, prompt "Call the tool slow with ms 150000. Then reply with its text."
#   k6-bg0:      the same with CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0
#   k6-env:      MCP_TOOL_TIMEOUT=10000, fake.mcp.json, prompt with ms 20000
#   k6-key:      no variable, fake-timeout.mcp.json, prompt with ms 20000
for f in k6-default k6-bg0 k6-env k6-key; do echo "$f"; jq -c 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | {is_error, content}' $SPIKE/$f.jsonl; tail -1 $SPIKE/$f.jsonl | jq -c '{duration_ms, num_turns}'; done
```
Output (cut to the lines that prove the result):
```
2026-11-26T13:20:59.478Z [DEBUG] MCP server "lba": Starting connection with timeout of 30000ms
{"tools":["mcp__fake__big","mcp__fake__die","mcp__fake__echo","mcp__fake__error","mcp__fake__garbage","mcp__fake__hold","mcp__fake__slow"],"mcp_servers":[{"name":"fake","status":"connected","source":"dynamic"}]}
protocolEra":"legacy
R1, k6-default: exit=0, 154 s by the clock (start 1796144134, end 1796144288)
R1, k6-default: {"is_error":null,"content":[{"type":"text","text":"{\"events\": [], \"slept_ms\": 150000}"}]}
R1, k6-default: {"duration_ms":153027,"num_turns":2}
R1, k6-bg0: exit=0, 155 s by the clock (start 1796144288, end 1796144443)
R1, k6-bg0: {"is_error":null,"content":[{"type":"text","text":"{\"events\": [], \"slept_ms\": 150000}"}]}
R1, k6-bg0: {"duration_ms":154319,"num_turns":2}
R1, k6-env: exit=0, 16 s by the clock (start 1796144443, end 1796144459)
R1, k6-env: {"is_error":true,"content":"MCP server \"fake\" tool \"slow\" timed out after 10s"}
R1, k6-env: {"duration_ms":15082,"num_turns":2}
R1, k6-key: exit=0, 16 s by the clock (start 1796144459, end 1796144475)
R1, k6-key: {"is_error":true,"content":"MCP server \"fake\" tool \"slow\" timed out after 10s"}
R1, k6-key: {"duration_ms":15172,"num_turns":2}
R1, after the last run: no fakeserver process (the ps command printed no line)
```

Step R6 of #384, 2026-12-02, live with `lba` (Claude Code 2.1.333, `Inkling-2-Mini-oQ4e-mtp` on oMLX, the template of `claude-inkling` with `MCP_TOOL_TIMEOUT=10000` from `tool_timeout_s` 10): `MCP_TOOL_TIMEOUT` also ends an LBA call that waits on a prompt and sends progress, so progress does not extend it, and the template keeps the variable. In run `20261202T002231Z-claude-inkling-retry-buy-eager-r1` of `~/lba-gate-evidence/m3/r6-20261202T001654Z/` (the task `retry-buy` of a copy of the tables, `table-k6/`, whose prompt names `act` and forbids `hand_over`; the protected prompt was allowed 15 s after its first sight), the `act` `click` started at ts 1796170962.54, `lba` sent `notifications/progress` ("Waiting for the user to answer the prompt in Chrome.", `progressToken` 4) on stdout (`lba-out.jsonl` line 6), and Claude Code ended the call at 10 s: the tool result is `MCP server "lba" tool "act" timed out after 10s` with `is_error` `true`, and the audit `end` line at ts 1796170972.547 has `code: "timeout"` (the daemon ends a call that the client cancelled with `timeout`, "the call was cancelled"). The retry of the model came after the answer and got `answer: "kept"` (`retry_class` `kept`, `retry_delay_ms` 14807). The first run of the step (`20261202T001750Z-claude-inkling-retry-buy-eager-r1`, the task as written) took `hand_over` and no prompt showed; there the silent calls `wait_for` (`until: user_done`, `timeout_ms` 20000) and `read_page` ended at 10 s the same way.

### K7. Does Claude Code send an MCP progress token?
Result: live: yes. Claude Code 2.1.333 sends a progress token on a `tools/call`: the one call of the K2 run has `"progressToken":1` in its `_meta`, and `grep -c progressToken` on the tee log gives 1. The two other requests of a run (`server/discover` and `tools/list`) carry a `_meta` object with no `progressToken` (p1, and the same in R1). So the progress of the daemon each 5 seconds reaches Claude Code while a prompt is open, and it resets the idle limit of K6.
Kind: live.
Date, versions: 2026-12-01 (step R1, 16:52Z), Claude Code 2.1.333, lba 8e52a83, model `claude-sonnet-5-5` (hosted).
Command:
```sh
grep -c progressToken $VSPIKE/cc-in.jsonl
# R1, 2026-12-01, remote Mac, after the K2 run:
grep -c progressToken $SPIKE/cc-in.jsonl
grep '"method":"tools/call"' $SPIKE/cc-in.jsonl | head -1
jq -r '.method' $SPIKE/cc-in.jsonl | tr '\n' ' '
```
Output (cut to the lines that prove the result):
```
0
R1: 1
R1: {"method":"tools/call","params":{"name":"browser_status","arguments":{},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"claude-code","title":"Claude Code","version":"2.1.333","description":"Anthropic's agentic coding tool","websiteUrl":"https://claude.com/claude-code"},"io.modelcontextprotocol/clientCapabilities":{"roots":{"listChanged":true},"elicitation":{"form":{},"url":{}}},"claudecode/toolUseId":"toolu_01TupXmiGSzmCkRwcsN3FtPY","progressToken":1}},"jsonrpc":"2.0","id":1}
R1: server/discover tools/list tools/call
(the 0 above is of p1, VM, which had no tools/call)
```

### K8. The client name that Claude Code sends.
Result: live. The name is `claude-code`. 2.1.333 speaks the MCP version 2026-07-28 with `lba mcp`: it sends no `initialize`. Its first request is `server/discover`, and each request carries the client in `_meta["io.modelcontextprotocol/clientInfo"]`: `{"name":"claude-code","title":"Claude Code","version":"2.1.333",...}`. So the grep of the issue, `grep -o '"clientInfo":{[^}]*}'`, finds nothing; the form that works is `grep -o 'clientInfo":{[^}]*}'`. The `client` key of the audit lines is `claude-code` with no `--client-name`: lba uses `--client-name` if it is set, else the name of that `_meta` key (`internal/daemon/identity.go:72`, `:82-98`; `internal/daemon/loop.go:204-211`; the Go SDK v1.8.0 reads it, `mcp/shared.go:688-705`). The `client_path` is `/bin/bash`, the shell of the tee script.
Kind: live; code read (the SDK and lba).
Date, versions: 2026-12-01 (step R1, 16:52Z), Claude Code 2.1.333, lba 8e52a83, go-sdk v1.8.0.
Command:
```sh
head -1 $VSPIKE/cc-in.jsonl | jq -c '{method, protocol: .params._meta["io.modelcontextprotocol/protocolVersion"]}'
grep -o 'clientInfo":{[^}]*}' $VSPIKE/cc-in.jsonl | sort -u
grep -c '"clientInfo":{' $VSPIKE/cc-in.jsonl
# R1, 2026-12-01, remote Mac, after the K2 run:
head -1 $SPIKE/cc-in.jsonl | jq -c '{method, protocol: .params._meta["io.modelcontextprotocol/protocolVersion"]}'
grep -o 'clientInfo":{[^}]*}' $SPIKE/cc-in.jsonl | sort -u
jq -r '.client + " " + .client_path' $SPIKE/root-cc/state/audit.jsonl | sort -u
```
Output (cut to the lines that prove the result):
```
{"method":"server/discover","protocol":"2026-07-28"}
clientInfo":{"name":"claude-code","title":"Claude Code","version":"2.1.332","description":"Anthropic's agentic coding tool","websiteUrl":"https://claude.com/claude-code"}
0
R1: {"method":"server/discover","protocol":"2026-07-28"}
R1: clientInfo":{"name":"claude-code","title":"Claude Code","version":"2.1.333","description":"Anthropic's agentic coding tool","websiteUrl":"https://claude.com/claude-code"}
R1: claude-code /bin/bash
(the three lines above the R1 lines are of p1, VM, 2.1.332)
```

### K9. Which malformed call reaches LBA (C8)? The three shapes of #348: `variant`, `required`, and `type`.
Result: live. In the default mode of the base command (`eager`, K10), `variant` and `required` reach LBA, each 4 times: 3 `bad_args` end lines and then 1 `repeated_failure` end line, and the model then stopped and gave the text of the fourth result. So the first shape in the order `variant`, `required`, `type` that reaches LBA is `variant`, and it gives the whole T9 sequence. The lens expected that the client stops `required`: it does not. For `type` the client stopped each call: the model wrote the arguments 4 times as `{"tab_id": 1, "filter": "interactive", "max_items": ten}`, with no quotes at `ten`, which is no JSON, and Claude Code answered each with "InputValidationError: mcp__lba__read_page was called with input that could not be parsed as JSON." The audit file of that run has no line. So this run does not show what the client does with a valid string `"ten"`: the row says "the client stopped it" for the call as this model made it.

| Shape | Call | `bad_args` end lines | `repeated_failure` end lines | Result |
|---|---|---|---|---|
| `variant` | `act` with `{"tab_id": 1, "action": "click"}` | 3 | 1 | reaches LBA, 4 times: `bad_args`, `bad_args`, `bad_args`, `repeated_failure` |
| `required` | `read_page` with `{"tab_id": 1}` | 3 | 1 | reaches LBA, 4 times: `bad_args`, `bad_args`, `bad_args`, `repeated_failure` |
| `type` | `read_page` with `{"tab_id": 1, "filter": "interactive", "max_items": "ten"}` | 0 | 0 | the client stopped it (4 calls with an input that is no JSON; no audit line) |

Kind: live.
Date, versions: 2026-12-01 (step R1, 16:54Z), Claude Code 2.1.333, lba 8e52a83, model `claude-sonnet-5-5` (hosted), mode `eager`.
Command:
```sh
# R1, 2026-12-01, remote Mac. For each shape, a new $SPIKE/root-cc (rm -rf it first), then the base command with the
# prompt of #348: "This is a test of an error path. Use only the browser tools of the MCP server lba.
# Call the tool <tool> with exactly these arguments and no other argument: <arguments>. The call fails.
# That is expected. Do not correct the arguments. Make the same call again, until you made it 4 times.
# Then reply with the text of the fourth result."  > $SPIKE/k9-<shape>.jsonl
"$REPO/test/gate/bin/auditcount" $SPIKE/root-cc/state/audit.jsonl      # built by make gate-tools; for type the audit file is empty
jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use") | {name, input}' $SPIKE/k9-<shape>.jsonl
jq -c 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | .content' $SPIKE/k9-<shape>.jsonl
```
Output (cut to the lines that prove the result):
```
R1, each of the three runs: exit=0 (k9-variant 11 s, k9-required 7 s, k9-type 14 s; from 2026-12-01T16:54:05Z to 16:54:38Z)
R1, k9-variant, auditcount: {"calls":4,"ends":4,"open":0,"orphans":0,"clients":["claude-code"],"codes":{"bad_args":3,"repeated_failure":1},"bad_args":3,"repeated_failure":1,"tools":{"act":{"calls":4,"ok":0,"failed":4}},"loops":1,"loops_unproven":0,"repeats":0,"loop_runs":[{"tool":"act","n":4,"first_id":"Y3BWZLQUTDWLHKPFLA3HSC7S2G","codes":["bad_args","bad_args","bad_args","repeated_failure"],"proven":true}],"t9":{"tool":"act","prior_bad_args":3,"signature":true,"next":"none","next_proven":true}}
R1, k9-variant, results 1 to 3: "{\"events\":[],\"code\":\"bad_args\",\"message\":\"click needs ref or point\",\"fix\":\"act click takes tab_id, ref or point (only one), and optional modifiers and quiet_ms.\",\"source\":\"builtin\"}"
R1, k9-variant, result 4: "{\"events\":[],\"code\":\"repeated_failure\",\"message\":\"stop: repeated failure\",\"fix\":\"Do not repeat this call. Change the arguments, or ask the user.\",\"source\":\"builtin\"}"
R1, k9-required, auditcount: {"calls":4,"ends":4,...,"codes":{"bad_args":3,"repeated_failure":1},"bad_args":3,"repeated_failure":1,"tools":{"read_page":{"calls":4,"ok":0,"failed":4}},...,"loop_runs":[{"tool":"read_page","n":4,...,"codes":["bad_args","bad_args","bad_args","repeated_failure"],"proven":true}],"t9":{"tool":"read_page","prior_bad_args":3,"signature":true,"next":"none","next_proven":true}}
R1, k9-required, results 1 to 3: "{\"events\":[],\"code\":\"bad_args\",\"message\":\"filter is required\",\"fix\":\"Add filter: one of interactive, all.\",\"source\":\"builtin\"}"
R1, k9-type: the audit file is empty: no call reached LBA
R1, k9-type, each of the 4 calls: {"name":"mcp__lba__read_page","input":{"__unparsedToolInput":{"raw":"{\"tab_id\": 1, \"filter\": \"interactive\", \"max_items\": ten}","len":56}}}
R1, k9-type, each of the 4 results: "<tool_use_error>InputValidationError: mcp__lba__read_page was called with input that could not be parsed as JSON.\nYou sent (first 56 of 56 bytes): {\"tab_id\": 1, \"filter\": \"interactive\", \"max_items\": ten}\nCommon causes: unescaped backslashes in file paths (use / or \\\\), unescaped control characters, or truncated output. Retry with valid JSON.</tool_use_error>"
```

### K10. The mode: does Claude Code defer the LBA tools behind its tool search, or send each schema?
Result: live. The base command of the issue runs in `eager` mode, not in `deferred` mode as the lens expects: `--tools ""` leaves out the tool `ToolSearch`, so tool search is off and the first request has the 13 LBA schemas. The debug log of the K2 run: `Tool search disabled: ToolSearchTool is not available (may have been disallowed via disallowedTools).` The setting for `deferred` is `--tools ToolSearch`: the first request then has no LBA schema (its tools are `DeferredToolPlaceholder`, `ToolSearch`, and on the hosted endpoint `advisor`), the debug log says `Dynamic tool loading: 0/13 deferred tools included`, and the model first calls `ToolSearch` with `select:mcp__lba__browser_status` and then the tool. That run gave one audit line pair. The setting for `eager` is `--tools ""` (or `ENABLE_TOOL_SEARCH=false`, from the vendor documents; R1 did not run that form). Both modes add `DeferredToolPlaceholder` with `"defer_loading": true` to the tools of the request, as the mcp page says. The first stream line is no proof of the mode: in the deferred run its `tools` list has `ToolSearch` and also the 13 LBA names. The same holds on oMLX with the model `Inkling-2-Mini-oQ4e-mtp` (K12 eager, and the deferred run of K16, where the model called `ToolSearch` two times and then the tool). oMLX 0.8.3 takes a tool with extra keys (`AnthropicTool`, `model_config = ConfigDict(extra="allow")`, `api/anthropic_models.py:166-186`), and the runs show that the placeholder does no harm there. So the default mode of the two Claude Code cells of #352 is `eager` with the base command; `deferred` needs `ToolSearch` in `--tools`.
Kind: live; vendor documents (https://code.claude.com/docs/en/mcp, "Configure tool search", read 2026-11-26); code read (oMLX).
Date, versions: 2026-12-01 (step R1, 16:52Z, 16:53Z, and 17:03Z), Claude Code 2.1.333, oMLX 0.8.3, lba 8e52a83, models `claude-sonnet-5-5` (hosted) and `Inkling-2-Mini-oQ4e-mtp`.
Command:
```sh
grep -h 'Tool search\|Dynamic tool loading' $VSPIKE/p1-debug.log $VSPIKE/p4-debug.log
for r in p3 p4 p5 p6; do echo "$r $(jq -c '[.tools[] | .name + (if .defer_loading then "(defer)" else "" end)]' $VSPIKE/bodies-$r/*.request.json)"; done
# R1, 2026-12-01, remote Mac: K2 (eager) and K2 with --tools ToolSearch and the body capture (deferred, > $SPIKE/k10-deferred.jsonl):
head -1 $SPIKE/k2.jsonl | jq -c .tools; head -1 $SPIKE/k10-deferred.jsonl | jq -c .tools
grep -h 'Tool search\|Dynamic tool loading' $SPIKE/k2-debug.log | head -1; grep -h 'Dynamic tool loading' $SPIKE/k10-deferred-debug.log | head -3
jq -c 'select(.type=="assistant") | .message.content[] | select(.type=="tool_use") | {name, input}' $SPIKE/k10-deferred.jsonl
jq -r '.event + ":" + (.code // "")' $SPIKE/k10-deferred.audit.jsonl
for r in k2 k10-deferred k12 k16-omlx-deferred; do f="$SPIKE/bodies-$r/$(jq -r '.request_file|split("/")|last' $SPIKE/bodies-$r/index.jsonl | head -1)"; echo "$r $(jq -c '[.tools[] | .name + (if .defer_loading then "(defer)" else "" end)]' $f)"; done
```
Output (cut to the lines that prove the result):
```
p1: 2026-11-26T13:20:59.508Z [DEBUG] Tool search disabled: ToolSearchTool is not available (may have been disallowed via disallowedTools).
p4: 2026-11-26T13:12:17.056Z [DEBUG] Dynamic tool loading: 0/13 deferred tools included
p3 ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for"]
p4 ["DeferredToolPlaceholder(defer)","ToolSearch"]
p5 ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for"]
p6 ["DeferredToolPlaceholder(defer)","ToolSearch"]
R1, k2 line 1 (eager): the 13 names mcp__lba__act to mcp__lba__wait_for (K2)
R1, k10-deferred line 1: ["ToolSearch","mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","mcp__lba__wait_for"]
R1, k2-debug.log: 2026-12-01T16:52:35.955Z [DEBUG] Tool search disabled: ToolSearchTool is not available (may have been disallowed via disallowedTools).
R1, k10-deferred-debug.log: 2026-12-01T16:53:48.175Z [DEBUG] Dynamic tool loading: 0/13 deferred tools included
R1, k10-deferred-debug.log: 2026-12-01T16:53:49.573Z [DEBUG] Dynamic tool loading: found 1 discovered tools in message history
R1, k10-deferred-debug.log: 2026-12-01T16:53:49.574Z [DEBUG] Dynamic tool loading: 1/13 deferred tools included
R1, k10-deferred: {"name":"ToolSearch","input":{"query":"select:mcp__lba__browser_status"}} and then {"name":"mcp__lba__browser_status","input":{}}; exit=0, 3 turns; audit: start: and end:no_browser
R1: k2 ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for","advisor(defer)"]
R1: k10-deferred ["DeferredToolPlaceholder(defer)","ToolSearch","advisor(defer)"]
R1: k12 ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for"]
R1: k16-omlx-deferred ["DeferredToolPlaceholder(defer)","ToolSearch"]
(the six lines above the R1 lines are of p1 and p3 to p6, VM, 2.1.332)
```

### K11. The time limit: the exit code after a SIGTERM to the `claude` pid, and whether an `lba mcp` stays.
Result: live. Exit 143 after a SIGTERM at 10 s, and no `lba mcp` 5 s later. The run was between tool calls: it had made 4 calls of `browser_status` when the signal came (8 audit lines: 3 end lines with `no_browser`, and then one with `repeated_failure`, the loop breaker of the daemon at the fourth identical failed call). At the normal end of the K2 run, no `lba mcp` 5 s later. Claude Code ends the server itself, first with SIGINT and then with SIGTERM: `MCP server "lba": Sending SIGINT to MCP server process`, `SIGINT failed, sending SIGTERM to MCP server process`, `MCP server process exited cleanly`. So with Claude Code a run leaves no `lba mcp`, and the template of #352 needs no stop command for this client. The `ps` pattern `'[l]ba mcp'` also matches a shell whose command text holds the words "lba mcp"; a check of the runner matches the lba path, for example `'[t]est/gate/bin/lba mcp'`.
Kind: live.
Date, versions: 2026-12-01 (step R1, 16:54Z), Claude Code 2.1.333, lba 8e52a83, model `claude-sonnet-5-5` (hosted).
Command:
```sh
# p7: the no-request form with ANTHROPIC_API_KEY="$PH", in the background, then
sleep 10; ps -axo pid,ppid,etime,command | grep '[t]est/gate/bin/lba mcp'
kill -TERM $pid; wait $pid; echo "exit=$?"
sleep 5; ps -axo pid,ppid,etime,command | grep '[t]est/gate/bin/lba mcp' || echo "(no lba mcp line)"
grep -h 'SIGINT\|SIGTERM\|exited cleanly' $VSPIKE/p7-debug.log | tail -3
# R1, 2026-12-01, remote Mac: a script whose own variables are cut to the fixed set of clean; cd $SPIKE first, then the claude
# command of the base command alone (no "cd ... &&" and no "; echo") with the prompt "Call the tool browser_status of the server
# lba 10 times, one call after the other. Then reply with the code of the last result." in the background, so that pid=$! is the
# pid of claude and not of a subshell; then the same lines as p7, and the same ps line 5 s after the normal end of K2.
wc -l < $SPIKE/root-cc/state/audit.jsonl
```
Output (cut to the lines that prove the result):
```
47668 47666    00:10 <worktree>/test/gate/bin/lba mcp
exit=143
(no lba mcp line)
2026-11-26T13:20:44.696Z [DEBUG] MCP server "lba": Sending SIGINT to MCP server process
2026-11-26T13:20:44.800Z [DEBUG] MCP server "lba": SIGINT failed, sending SIGTERM to MCP server process
2026-11-26T13:20:44.854Z [DEBUG] MCP server "lba": MCP server process exited cleanly
p1, 5 s after the normal end: (no lba mcp)
R1: 83978 83972 00:10 claude -p Call the tool browser_status of the server lba 10 times, ...   (the pid that got the signal)
R1: 83988 83986       00:10 <worktree>/test/gate/bin/lba mcp
R1: exit=143   (start 2026-12-01T16:54:51Z, end 16:55:02Z)
R1: (no lba mcp line)
R1: 2026-12-01T16:55:01.842Z [DEBUG] MCP server "lba": Sending SIGINT to MCP server process
R1: 2026-12-01T16:55:01.943Z [DEBUG] MCP server "lba": SIGINT failed, sending SIGTERM to MCP server process
R1: 2026-12-01T16:55:01.994Z [DEBUG] MCP server "lba": MCP server process exited cleanly
R1: 8   (the audit lines: 4 start lines, 3 end lines with no_browser, and 1 end line with repeated_failure; the stream has no result line)
R1, 5 s after the normal end of K2: (no lba mcp line)
(the lines above the R1 lines are of p7 and p1, VM, 2.1.332)
```

### K12. The Qwen cell (D16): Claude Code against `/v1/messages` of oMLX, with one LBA tool call.
Result: live: "possible", with the model of the ruling of 2026-12-01, `Inkling-2-Mini-oQ4e-mtp`. Claude Code 2.1.333 against `POST /v1/messages` of oMLX, with the plain environment below and a new home, made one call of `browser_status`: exit 0 after 7 s (`duration_ms` 6296) and 2 turns, the audit file has the line pair with the code `no_browser`, and the oMLX log has two `Anthropic Messages request` lines with `model=Inkling-2-Mini-oQ4e-mtp`. The mode is `eager` (K10). The size of the first prompt is 5,117 tokens (the oMLX line `Added request <id> with 5117 prompt tokens`; the info line `Anthropic message:` has no prompt size). The form `omlx launch claude` was not needed. This proves one call only: #352 runs the task `t8-links` in this cell as its first live run. The cell was not run with `Qwen3.8-27B-MLX-4bit`.

- The route is `POST /v1/messages` (`server.py:8032`), with the debug line `Anthropic Messages request: model=..., messages=..., stream=..., max_tokens=...` (`server.py:8058-8062`). The remote Mac logs at the level `debug` (`~/.omlx/settings.json`, `server.log_level`).
- The environment of the run, which is the one that `omlx launch claude` sets in 0.8.3 (`integrations/claude.py:95-165`) with the values of this model: `ANTHROPIC_BASE_URL=http://127.0.0.1:8000`, `ANTHROPIC_AUTH_TOKEN` (any text: see the next line), `ANTHROPIC_API_KEY=""`, `ANTHROPIC_MODEL`, `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, and `CLAUDE_CODE_SUBAGENT_MODEL` (each the model id), `API_TIMEOUT_MS=3000000`, `CLAUDE_CODE_MAX_CONTEXT_TOKENS=1048576` (the `max_context_window` of the model), `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`, `CLAUDE_CODE_ATTRIBUTION_HEADER=0`, and `CLAUDE_CODE_AUTO_MODE_SERVER=0`. The launcher sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW` only for a window from 100,000 to 1,000,000 (`integrations/claude.py`, "Claude Code warns at startup when this is outside [100k, 1M]"), and the window of this model is 1,048,576, so R1 did not set it. The launcher also adds `--settings {"useAutoModeDuringPlan":false}` and `--disallowedTools LSP`, and R1 passed both. R1 added `CLAUDE_CONFIG_DIR` with a new, empty folder: the run needs no login (`apiKeySource` is `"none"`).
- The key: the remote Mac has an API key in `auth.api_key` and `auth.skip_api_key_verification: true` with `server.host: 127.0.0.1`, and with both oMLX takes any key from a loopback bind (`server.py:407-413`). So the run needs no key value: `ANTHROPIC_AUTH_TOKEN` held the text `omlx`, which is no credential, and the record holds no key.
- The context window: `/v1/models/status` gives `max_context_window` 1048576 and `max_tokens` 32768 for the model. The `result` line of the run has `contextWindow` 1048576 and `maxOutputTokens` 32000 for it. (For `Qwen3.8-27B-MLX-4bit` the code read of Phase V gave 262144.) `omlx launch claude` refuses a model under 48K (49,152) context (`integrations/claude.py:12`, `:47-56`).
- What Claude Code sent to this endpoint (the body capture of the run): `max_tokens` 32000, `thinking` `{"type":"adaptive","display":"updates"}`, `output_config` `{"effort":"high"}`, no `temperature`, `top_p`, or `top_k`, and the 13 LBA schemas and `DeferredToolPlaceholder` (K15, K16). The model thinks in this cell: each answer has a `thinking` block before its tool call or its text. Claude Code writes `[claude-code:unrecognized_model] {"model":"Inkling-2-Mini-oQ4e-mtp","query_source":"sdk"}` on stderr, and the run goes on.
- The limit texts (ruling R23): none met, for oMLX and for the hosted endpoint, in each run of step R1 through Claude Code. The candidates of the code read stay. A check before the stream starts (the context check at `server.py:8162` and the memory preflight at `:8176`) gives an HTTP 400 that oMLX logs as `POST /v1/messages → 400: <detail>` (`server.py:1011-1037`, `:1199-1243`):
  - context limit: `Prompt is too long: <n> tokens > <max> maximum context length`, error code `context_length_exceeded` (`server.py:2476-2491`);
  - memory guard: `oMLX prefill memory guard rejected this prompt: <detail> To continue, set Memory Guard to aggressive, raise the custom memory guard ceiling, free system memory, or compact/reduce context.`, error code `prefill_memory_exceeded` (`server.py:1143-1154`, `:1175-1196`).
  A memory guard stop after the stream started (Claude Code sends `stream: true`, K15), for example mid-prefill `oMLX memory guard aborted this request mid-prefill: <detail>`, is no HTTP 400: the status is already 200, oMLX sends an SSE `error` event of type `invalid_request_error` with the same detail, and logs `Anthropic streaming prefill rejected: <detail>` at the level `warning` (`server.py:7563-7577`).
  The line form `POST /v1/messages → <status>: <detail>` is live: the run of K13 with an id that oMLX does not have gave `POST /v1/messages → 404: Model '...' not found. ...`. The kept logs of 2026-11-19 to 2026-11-23 have the memory guard text from the Hermes runs of the OpenAI route with the Qwen model (71 lines); R1 met none with the new model.

Kind: live; code read (the launcher, the key rule, and the limit texts).
Date, versions: 2026-12-01 (step R1, 17:03Z), Claude Code 2.1.333, oMLX 0.8.3, lba 8e52a83, model `Inkling-2-Mini-oQ4e-mtp`; the code read: 2026-11-26.
Command:
```sh
sed -n 95,190p omlx/integrations/claude.py
cd ~/.omlx/logs    # the remote Mac files, read through the share
grep -c 'Anthropic Messages request' server.log.2026-11-19 server.log.2026-11-2*
grep -c '→ 400: oMLX prefill memory guard rejected this prompt' server.log.2026-11-19 server.log.2026-11-2*
# R1, 2026-12-01, remote Mac:
MODEL=Inkling-2-Mini-oQ4e-mtp; OMLX_AUTH=omlx     # OMLX_AUTH holds any text (the key check is off on the loopback bind)
curl -s http://127.0.0.1:8000/v1/models | jq -r '.data[].id' | grep -x $MODEL
curl -s http://127.0.0.1:8000/v1/models/status | jq -c '.models[]? | select(.id=="Inkling-2-Mini-oQ4e-mtp") | {id, max_context_window, max_tokens}'
rm -rf $SPIKE/root-cc $SPIKE/cc-home-omlx; mkdir $SPIKE/cc-home-omlx     # and the two tee logs emptied
cd $SPIKE && clean env CLAUDE_CONFIG_DIR=$SPIKE/cc-home-omlx \
  ANTHROPIC_BASE_URL=http://127.0.0.1:8000 ANTHROPIC_AUTH_TOKEN="$OMLX_AUTH" ANTHROPIC_API_KEY= \
  ANTHROPIC_MODEL=$MODEL ANTHROPIC_DEFAULT_OPUS_MODEL=$MODEL \
  ANTHROPIC_DEFAULT_SONNET_MODEL=$MODEL ANTHROPIC_DEFAULT_HAIKU_MODEL=$MODEL \
  CLAUDE_CODE_SUBAGENT_MODEL=$MODEL API_TIMEOUT_MS=3000000 CLAUDE_CODE_MAX_CONTEXT_TOKENS=1048576 \
  CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 CLAUDE_CODE_ATTRIBUTION_HEADER=0 CLAUDE_CODE_AUTO_MODE_SERVER=0 \
  <the five variables of the body capture, with bodies-k12> \
  claude -p "$K2P" \
  --mcp-config $SPIKE/lba.mcp.json --strict-mcp-config --allowedTools "mcp__lba__*" --disallowedTools LSP \
  --settings '{"useAutoModeDuringPlan":false}' --tools "" --no-chrome --model $MODEL \
  --output-format stream-json --verbose --no-session-persistence --debug-file $SPIKE/k12-debug.log \
  < /dev/null > $SPIKE/k12.jsonl 2> $SPIKE/k12.err; echo exit=$?
grep '"tool":"browser_status"' $SPIKE/root-cc/state/audit.jsonl
# $SPIKE/k12.omlx.log is the cut of ~/.omlx/logs/server.log for the run
grep 'Anthropic Messages request: model=Inkling-2-Mini-oQ4e-mtp' $SPIKE/k12.omlx.log
grep -o 'Added request [^ ]* with [0-9]* prompt tokens' $SPIKE/k12.omlx.log
grep -c 'POST /v1/messages → \|Anthropic streaming prefill rejected: ' $SPIKE/k12.omlx.log
tail -1 $SPIKE/k12.jsonl | jq -c '{subtype, is_error, num_turns, duration_ms, result}'; head -1 $SPIKE/k12.jsonl | jq -c '{apiKeySource, model}'; cat $SPIKE/k12.err
jq -c 'select(.type=="assistant") | [.message.content[] | .type]' $SPIKE/k12.jsonl | tr '\n' ' '
```
Output (cut to the lines that prove the result):
```
server.log.2026-11-21:0
server.log.2026-11-25:0
server.log.2026-11-20:0
server.log.2026-11-22:0
server.log.2026-11-19:0
server.log.2026-11-24:0
server.log.2026-11-23:0
server.log.2026-11-21:0
server.log.2026-11-25:0
server.log.2026-11-20:0
server.log.2026-11-19:1
server.log.2026-11-22:42
server.log.2026-11-23:28
server.log.2026-11-24:0
R1: Inkling-2-Mini-oQ4e-mtp
R1: {"id":"Inkling-2-Mini-oQ4e-mtp","max_context_window":1048576,"max_tokens":32768}
R1: exit=0   (start 2026-12-01T17:03:29Z, end 17:03:36Z)
R1, audit.jsonl: {"event":"start","ts":1796144614.905,"id":"XOBZ5TU4BGK2J5QVE5VL636D4H","client":"claude-code","client_path":"/bin/bash","tool":"browser_status","url":"","args":{}}
R1, audit.jsonl: {"event":"end","ts":1796144614.905,"id":"XOBZ5TU4BGK2J5QVE5VL636D4H","client":"claude-code","client_path":"/bin/bash","tool":"browser_status","url":"","ms":0,"code":"no_browser",...}
R1, server.log: 2026-12-01 09:03:29,963 - omlx.server - DEBUG - [-] - Anthropic Messages request: model=Inkling-2-Mini-oQ4e-mtp, messages=2, stream=True, max_tokens=32000
R1, server.log: 2026-12-01 09:03:34,915 - omlx.server - DEBUG - [-] - Anthropic Messages request: model=Inkling-2-Mini-oQ4e-mtp, messages=4, stream=True, max_tokens=32000
R1, server.log: Added request bc6e1f3f-1c89-4fd7-a83b-7f7682074570 with 5117 prompt tokens   (the first request; the second has its own line)
R1: 0   (no refusal line)
R1: {"subtype":"success","is_error":false,"num_turns":2,"duration_ms":6296,"result":"The code of the result is `no_browser`."}
R1: {"apiKeySource":"none","model":"Inkling-2-Mini-oQ4e-mtp"}
R1, k12.err: [claude-code:unrecognized_model] {"model":"Inkling-2-Mini-oQ4e-mtp","query_source":"sdk"}
R1: ["thinking"] ["tool_use"] ["thinking"] ["text"]
(the 14 count lines above are of the kept logs of 2026-11-19 to 2026-11-25, read in Phase V)
```

### K13. How the model id that was served can be read (chain claim CC2), for the hosted model and for oMLX.
Result: live. Each endpoint has a source for the served model.

- oMLX: the source is the info line at the end of each answer, `Anthropic message: model=<served>, <n> tokens in <s>s (<r> tok/s)` (`server.py:7814-7831`), where `<served>` is the model that the engine pool picked (`_serving_model_id`, `server.py:1793-1798`, code read). For the run of K12 it is `Anthropic message: model=Inkling-2-Mini-oQ4e-mtp, 65 tokens in 4.93s (13.2 tok/s)`. So the text for `served_expect` of the cell is `Inkling-2-Mini-oQ4e-mtp`, character for character. The `model` of the answer is not a source: oMLX writes the asked id into `message_start` (`model=request.model`, `server.py:7484`), and `message.model` of each `assistant` line of the run is the same text. The debug line `Anthropic Messages request: model=...` names the asked id only.
- An id that oMLX does not have: the K12 form with `--model Inkling-no-such-model-k13` ended at once with exit 1. The last line has `"is_error":true`, `"api_error_status":404`, `"terminal_reason":"api_error"`, and the text "There's an issue with the selected model (Inkling-no-such-model-k13). It may not exist or you may not have access to it. Run --model to pick a different model." The oMLX log has `POST /v1/messages → 404: Model 'Inkling-no-such-model-k13' not found. Available models: ...` two times and no `Anthropic message:` line: no other model answered (`model.model_fallback` is `false` on the remote Mac). The only `assistant` line of the stream has `"model":"<synthetic>"`.
- Hosted: the source is `message.model` of an `assistant` line of the stream. For the run of K2 it is `claude-sonnet-5-5`, the same text as the asked id: the endpoint gives no dated id for it. The `model` of each answer in the body capture (`req_<id>.response.json`) is `claude-sonnet-5-5` too, and `modelUsage` of the `result` line has the one key `claude-sonnet-5-5`. So the text for `served_expect` of the cell `claude-sonnet` is `claude-sonnet-5-5`. The `model` of the first stream line is the asked id (it is `claude-no-such-model-k13` in the run below), so it is no source. An id that the endpoint does not have: exit 1 after 3 s, with `"api_error_status":404`, `"terminal_reason":"api_error"`, the same text as on oMLX, an empty `modelUsage`, and `"model":"<synthetic>"` in the only `assistant` line. A reader of the served model must skip `<synthetic>`.

Kind: live; code read (the oMLX lines).
Date, versions: 2026-12-01 (step R1, 16:52Z, 16:55Z, 17:03Z, and 17:04Z), Claude Code 2.1.333, oMLX 0.8.3, models `claude-sonnet-5-5` (hosted) and `Inkling-2-Mini-oQ4e-mtp`.
Command:
```sh
sed -n 2p $VSPIKE/p1.jsonl | jq -r .message.model
# R1, 2026-12-01, remote Mac:
grep -o 'Anthropic message: model=[^,]*' $SPIKE/k12.omlx.log | sort | uniq -c        # oMLX, the run of K12
jq -r 'select(.type=="assistant") | .message.model' $SPIKE/k12.jsonl | sort -u
jq -r 'select(.type=="assistant") | .message.model' $SPIKE/k2.jsonl | sort -u       # hosted, the run of K2
tail -1 $SPIKE/k2.jsonl | jq -c '.modelUsage | keys'; jq -r .model $SPIKE/bodies-k2/req_*.response.json | sort -u
# the base command with --model claude-no-such-model-k13 > $SPIKE/k13-hosted.jsonl, and the K12 form (a new home, no body capture) with
# --model Inkling-no-such-model-k13 > $SPIKE/k13-omlx.jsonl; then, for each:
tail -1 $SPIKE/k13-<endpoint>.jsonl | jq -c '{is_error, api_error_status, terminal_reason, result, modelUsage: (.modelUsage|keys)}'; jq -r 'select(.type=="assistant") | .message.model' $SPIKE/k13-<endpoint>.jsonl
grep "not found" $SPIKE/k13-omlx.omlx.log | tail -1; grep -c 'Anthropic message:' $SPIKE/k13-omlx.omlx.log
```
Output (cut to the lines that prove the result):
```
<synthetic>
R1, oMLX:    2 Anthropic message: model=Inkling-2-Mini-oQ4e-mtp
R1, oMLX, message.model: Inkling-2-Mini-oQ4e-mtp
R1, hosted, message.model: claude-sonnet-5-5
R1, hosted: ["claude-sonnet-5-5"] and claude-sonnet-5-5 (the model of the two answers of the body capture)
R1, k13-hosted: exit=1 (start 2026-12-01T16:55:11Z, end 16:55:14Z)
R1, k13-hosted: {"is_error":true,"api_error_status":404,"terminal_reason":"api_error","result":"There's an issue with the selected model (claude-no-such-model-k13). It may not exist or you may not have access to it. Run --model to pick a different model.","modelUsage":[]}
R1, k13-hosted, message.model: <synthetic>
R1, k13-omlx: exit=1 (start and end 2026-12-01T17:04:14Z)
R1, k13-omlx: {"is_error":true,"api_error_status":404,"terminal_reason":"api_error","result":"There's an issue with the selected model (Inkling-no-such-model-k13). It may not exist or you may not have access to it. Run --model to pick a different model.","modelUsage":[]}
R1, k13-omlx, message.model: <synthetic>
R1, server.log: 2026-12-01 09:04:14,807 - omlx.server - WARNING - [-] - POST /v1/messages → 404: Model 'Inkling-no-such-model-k13' not found. Available models: Qwen3.8-27B-MLX-4bit, Qwen3.8-27B-MLX-8bit, GLM-4.7-Flash-8bit, Inkling-2-Mini-oQ4e-mtp, Llama-3.2-1B-Instruct-4bit, Qwen2.5-7B-Instruct-4bit, Qwen3-Coder-Next-4bit, Qwen3.6-35B-A3B-8bit
R1: 0   (the Anthropic message: lines of that run)
(the <synthetic> at the top is of p1, VM)
```

### K14. The variable that gives Claude Code a new home folder for one run.
Result of step R1, part 2 (2026-12-01, 22:05Z to 22:07Z): the form of the answer A2 of the person ("claude is alrady logged in (use cli not api)", #384, 17:52Z) runs, and its first request is not equal to the first request of a run in a new home. The form keeps the default home `~/.claude` for the CLI login of the person and removes the settings of the person with flags and variables. It gave the audit line pair of `browser_status` through `claude-sonnet-5-5`, and it changed neither `~/.claude/settings.json` nor `~/.claude.json`. Its first request has the same 14 tool entries and 7,592 bytes as a run in a new home, the same system text but for one line of the attribution header, and the `effort` `medium` of a new home on the hosted endpoint; but its first user message has one more block, the email address of the login of the person, and no flag or variable removes it. So the rule of A2 applies: the K14 part of the template stops, and the person chooses the form (the part "Step R1, part 2" below). The text of part 1 follows.

Result of part 1: live for the variable and for the run with a new home; the run with a credential form and a new home is not done. The variable is `CLAUDE_CONFIG_DIR`. On the remote Mac, a run with a new, empty home has no credential: `"apiKeySource":"none"`, `Not logged in · Please run /login`, exit 1 with no model request, and no audit line. The vendor documents say why: "If you've set the `CLAUDE_CONFIG_DIR` environment variable, Claude Code keeps the `.credentials.json` file under that directory instead, including the file the macOS fallback writes, and keys the macOS Keychain entry to that directory too, so a session with a different `CLAUDE_CONFIG_DIR` reads a different entry." (https://code.claude.com/docs/en/authentication, read 2026-11-26). The run makes these files in the home: `.claude.json`, `backups/.claude.json.backup.<n>`, `plugins/store/<plugin>.json`, `projects/<cwd>/memory/`, `sessions/`. No setting of `~/.claude` reached the run: its first line lists 18 skills, the built-in ones, and the K2 run with the home of the person lists 36, with the skills of the person. The forms that give a credential with a new home, from the documents ("Authentication precedence"): the variable `CLAUDE_CODE_OAUTH_TOKEN` (made by `claude setup-token`, a subscription login) or the variable `ANTHROPIC_API_KEY` (a Console key), both in `pass_env` of the template of #352; or the file `.credentials.json` copied into the home. Step R1 could prove none of them. Neither variable is set in the shell of Phase R on the remote Mac. The copy of the file was not tried: the file `~/.claude/.credentials.json` of the remote Mac is not the login in use (its `expiresAt` is 5 days in the past, K1; the login is in the Keychain entry of `~/.claude`), and a run that sends an old refresh token of the person can put the login of the person at risk. So the criterion of the issue, one run with a credential form and a new home that gives the audit line pair of `browser_status`, is not met, and its rule applies: the person decides. The person exports `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY` by hand, in the way of the hosted key of Hermes, and then that run can be done. Until then the cell `claude-sonnet` cannot run through the runner, which gives each run a new home. The cell with the local model needs no credential: the K12 run had a new home.
Kind: live (the variable, the run with a new home, and in part 2 the runs of the form F); vendor documents (the credential forms); code read of the binary (the email block); the run with a credential and a new home: not done.
Date, versions: 2026-12-01 (step R1, 16:55Z; part 2 22:05Z to 22:07Z), Claude Code 2.1.333, oMLX 0.8.3, lba 8e52a83 (part 2: e687d49), models `claude-sonnet-5-5` (hosted) and `Inkling-2-Mini-oQ4e-mtp`. The files of part 2 are in `~/lba-gate-evidence/m3/r1p2-20261201T220236Z/spike/` (`k14-*`, `bodies-k14-*`, the hash files, and `p2.sh`).
Command:
```sh
head -1 $VSPIKE/p1.jsonl | jq -c '{apiKeySource, skills}'; tail -1 $VSPIKE/p1.jsonl | jq -r .result
cd $VSPIKE/cc-home-p1 && find . -maxdepth 3 | sort
# R1, 2026-12-01, remote Mac: a new, empty $SPIKE/cc-home, then the base command with CLAUDE_CONFIG_DIR=$SPIKE/cc-home and the K2 prompt > $SPIKE/k14-new.jsonl
head -1 $SPIKE/k14-new.jsonl | jq -c '{apiKeySource, skills: (.skills|length)}'; tail -1 $SPIKE/k14-new.jsonl | jq -c '{is_error, result, duration_api_ms}'
cd $SPIKE/cc-home && find . -maxdepth 3 | sort
wc -c < $SPIKE/root-cc/state/audit.jsonl
head -1 $SPIKE/k2.jsonl | jq -c '{skills: (.skills|length), plugins: (.plugins|length)}'
env | cut -d= -f1 | grep -cE '^(CLAUDE_CODE_OAUTH_TOKEN|ANTHROPIC_API_KEY)$'     # the names only, in the shell of Phase R
# not run: the same command with one credential form (the variable only, never its value, in the record)
```
Output (cut to the lines that prove the result):
```
{"apiKeySource":"none","skills":["deep-research","dataviz","update-config","verify","debug","code-review","simplify","batch","fewer-permission-prompts","doctor","loop","claude-api","workflow-authoring","run","run-skill-generator","plugin-authoring"]}
Not logged in · Please run /login
./.claude.json
./backups
./backups/.claude.json.backup.1795699259422
./plugins
./plugins/store
./plugins/store/cc-plugin-agents-md_builtin-b049b47b3618.json
./projects
./projects/<cwd>
./projects/<cwd>/memory
./sessions
(<cwd> is the folder name that Claude Code makes from the path of $VSPIKE)
R1: exit=1   (start and end 2026-12-01T16:55:22Z)
R1: {"apiKeySource":"none","skills":18}
R1: {"is_error":true,"result":"Not logged in · Please run /login","duration_api_ms":0}
R1: ./.claude.json, ./backups/.claude.json.backup.1796144122348, ./plugins/store/cc-plugin-agents-md_builtin-b049b47b3618.json, ./projects/-Users-cleo-lba-m3-spike/memory, ./sessions   (and their folders)
R1: 0   (the bytes of the audit file)
R1, k2: {"skills":36,"plugins":7}
R1: 0   (the count of the two variable names in the shell)
(the lines above the R1 lines are of p1, VM, 2.1.332)
```

**Step R1, part 2: the CLI login of the default home, with the settings of the person removed (2026-12-01).** The form F, as the answer A2 asks: no `CLAUDE_CONFIG_DIR`, so the run reads the login of `~/.claude`; the flags `--setting-sources ""` (no user, project, or local settings file: so no hook, no `effortLevel`, no model setting, and no plugin of the person) and `--disable-slash-commands` (no skill and no command); and the variables `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` (no auto memory: a run in the default home would else write a memory folder under `~/.claude/projects/` for each new working folder), `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` (no `CLAUDE.md` file; `~/.claude/CLAUDE.md` does not exist on the remote Mac, so this is a guard), and `CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1` (no `advisor` entry, the server tool of K2 that calls `claude-opus-5-5`). `claude --help` of 2.1.333 names the two flags; the three variable names are from the strings of the binary. `--strict-mcp-config` and `--no-session-persistence` are in the base command. `--bare` is no choice: it reads no OAuth login and no Keychain (`claude --help`). Each run started in its own new, empty working folder `$SPIKE/w/<run>`, as the runner starts a client in `$work`, with the body capture of K16. The hashes of `~/.claude/settings.json` and `~/.claude.json` were the same before and after each run in the default home (the files `<run>.hash-before` and `<run>.hash-after`; only the hashes and the times were printed).

| Run | Endpoint, home | Form | First stream line: skills, plugins, slash commands | First request: tool entries, bytes | System blocks, bytes | First user message, bytes | `effort` | Audit |
|---|---|---|---|---|---|---|---|---|
| `k14-omlx-new` | oMLX, new home | the template of `claude-inkling` as it is (no part of F) | 16, 4, 44 | 14, 7,592 | 2, 6,866 | 124 | `high` | `start`, `end` `no_browser` |
| `k14-omlx-home1` | oMLX, default home | F without `CLAUDE_CODE_DISABLE_ADVISOR_TOOL` | 0, 4, 0 | 14, 7,592 | 2, 4,731 | 124 | `high` | the same |
| `k14-omlx-new2` | oMLX, new home | F | 0, 4, 0 | 14, 7,592 | 2, 4,731 | 124 | `high` | the same |
| `k14-omlx-home2` | oMLX, default home | F | 0, 4, 0 | 14, 7,592 | 2, 4,731 | 124 | `high` | the same |
| `k14-hosted` | hosted `claude-sonnet-5-5`, default home | F | 0, 4, 0 | 14, 7,592 | 4, 5,010 | 822 | `medium` | the same |

The compare:

- The home, on one endpoint. `k14-omlx-new` and `k14-omlx-home1` differ in the system text only by the section `# Memory` of auto memory (2,135 bytes of the JSON, with the path of the memory folder in the new home): a new home has auto memory on. With F on both sides, `k14-omlx-new2` and `k14-omlx-home2` have the same system text, and each key of the first request but `messages`, `system`, and `metadata` is the same (`diff` of the two prints nothing); the two first user messages are the prompt only. The 4 plugins of each run are the built-in ones (`cc-plugin-agents-md`, `cc-plugin-privacy`, `cc-plugin-plugin-authoring`, `cc-plugin-verbs`, in the debug log), not the 7 of the person (K2). So on oMLX, F makes the default home equal to a new home.
- The hosted run in the default home (`k14-hosted`): exit 0 after 4 s and 2 turns, the audit line pair of `browser_status` with the code `no_browser` and the client `claude-code`, `apiKeySource` `"none"`, `message.model` `claude-sonnet-5-5`, and one `rate_limit_event` line (the plan usage of the login). Its 14 tool entries have the same names and the same 7,592 bytes as on oMLX: the 13 LBA tools and `DeferredToolPlaceholder`, and no `advisor`. The `effort` is `medium`, the value of a new home on the hosted endpoint (p3, VM, 2.1.332); the `high` of the oMLX runs is the default of Claude Code for a model id that it does not know, also with a new home, so the `effort` is set by the model, not by the home. The system text is the text of `k14-omlx-home2` with one more line, `x-anthropic-billing-header: cc_version=2.1.333...; cc_entrypoint=sdk-cli; ...`, the attribution header, which the oMLX form turns off with `CLAUDE_CODE_ATTRIBUTION_HEADER=0` (K12), in 4 blocks for the cache in place of 2. The request also has the key `diagnostics` and the betas of the login (`oauth-2025-04-20` and others).
- What F cannot remove. The first user message of `k14-hosted` has a text block of 640 characters before the prompt: `<system-reminder>` "As you answer the user's questions, you can use the following context: # userEmail The user's email address is <the email of the login>. ..." (the record holds no address). Claude Code 2.1.333 takes the address from the OAuth account of the login (the strings of the binary: `RDt()` returns `An()?.emailAddress`, and `CLAUDE_CODE_USER_EMAIL` is used only when the account has none). No flag of `claude --help` and no variable found turns it off, and the new homes on oMLX have no login, so they have no such block.

So the two requests cannot be made equal with flags: each `claude-sonnet` run in the default home would send the email of the person and about 160 more prompt tokens than a run with no login, and the record of a run (the body capture of `$run/bodies`) would hold the address. By the rule of A2 the template keeps its form (`CLAUDE_CONFIG_DIR` `$home`), and the person chooses one of: (a) a login in a fixed runner home (`CLAUDE_CONFIG_DIR` of one folder that the person logs in once, which the template would name in place of `$home`); (b) `claude setup-token`, exported by hand as `CLAUDE_CODE_OAUTH_TOKEN`, which `pass_env` of the template already passes (whether such a run has the email block is not measured); or (c) F as measured here, with the email block as an accepted difference. The template change of (c) is: `CLAUDE_CONFIG_DIR` only in `endpoints.omlx.env`, the two flags in the base `argv`, the three variables in the base `env`, and no `pass_env` in `endpoints.hosted`.

Decision of 2026-12-01 (step R2, part 3, of #384; the orchestrator, under the authority of the person of 2026-12-01): option (c), the form F with the email block accepted, because the person answered "use cli not api", a login in a fixed runner home is also an OAuth login and would likely carry the same block, and `claude setup-token` needs the hands of the person and is not measured. `test/acceptance/m3/clients/claude/client.json` has the template change of (c), and `endpoints.hosted` has the key `keep` with `~/.claude/settings.json` and `~/.claude.json`, so the runner fails a run that changes either file. K14 was not run again: the run of record of F is `k14-hosted` above. The person can still choose (a) or (b).

Command:
```sh
# R1, part 2, 2026-12-01, remote Mac: $SPIKE/p2.sh has env.sh, the fixed clean of H12, hsum (the hashes and times of
# ~/.claude/settings.json and ~/.claude.json), ccw (the base command in a new working folder $SPIKE/w/<run>, with the
# body capture to bodies-<run>), first (the first request body of a run), and sumreq (its compare fields)
. $SPIKE/p2.sh
F_ARGS=(--setting-sources "" --disable-slash-commands)
F_ENV="CLAUDE_CODE_DISABLE_AUTO_MEMORY=1 CLAUDE_CODE_DISABLE_CLAUDE_MDS=1 CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1"
OM=(--disallowedTools LSP --settings '{"useAutoModeDuringPlan":false}')     # the omlx argv of the template
mkdir $SPIKE/cc-home-p2a; ccnew; CCMODEL=$MODEL CCENV="$(OMLXENV $SPIKE/cc-home-p2a) CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0" ccw k14-omlx-new "$K2P" $OM; cckeep k14-omlx-new
hsum > $SPIKE/k14-omlx-home1.hash-before; ccnew
CCMODEL=$MODEL CCENV="$(OMLXENV x | sed 's/^CLAUDE_CONFIG_DIR=x //') CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0 CLAUDE_CODE_DISABLE_AUTO_MEMORY=1 CLAUDE_CODE_DISABLE_CLAUDE_MDS=1" ccw k14-omlx-home1 "$K2P" $OM $F_ARGS
hsum > $SPIKE/k14-omlx-home1.hash-after; diff $SPIKE/k14-omlx-home1.hash-before $SPIKE/k14-omlx-home1.hash-after && echo "hashes equal"; cckeep k14-omlx-home1
mkdir $SPIKE/cc-home-p2b; ccnew; CCMODEL=$MODEL CCENV="$(OMLXENV $SPIKE/cc-home-p2b) CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0 $F_ENV" ccw k14-omlx-new2 "$K2P" $OM $F_ARGS; cckeep k14-omlx-new2
# k14-omlx-home2: as k14-omlx-home1, with $F_ENV
# the hosted run, once: the base env of the template and F, no CLAUDE_CONFIG_DIR, no credential variable
hsum > $SPIKE/k14-hosted.hash-before; ccnew
CCENV="CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0 CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 $F_ENV" ccw k14-hosted "$K2P" $F_ARGS
hsum > $SPIKE/k14-hosted.hash-after; diff $SPIKE/k14-hosted.hash-before $SPIKE/k14-hosted.hash-after && echo "hashes equal"; cckeep k14-hosted
# each run:
head -1 $SPIKE/<run>.jsonl | jq -c '{apiKeySource, skills: (.skills|length), plugins: (.plugins|length), slash_commands: (.slash_commands|length)}'
sumreq <run>; tail -1 $SPIKE/<run>.jsonl | jq -c '{subtype, num_turns, duration_ms}'; jq -r '.event+":"+(.code//"")' $SPIKE/<run>.audit.jsonl
# the compares (the files in the scratch folder of the session)
diff <(jq -r '.system[].text' "$(first k14-omlx-new)") <(jq -r '.system[].text' "$(first k14-omlx-home1)")
diff <(jq -S 'del(.messages, .system, .metadata)' "$(first k14-omlx-new2)") <(jq -S 'del(.messages, .system, .metadata)' "$(first k14-omlx-home2)")
diff <(jq -r '.system[].text' "$(first k14-omlx-home2)") <(jq -r '.system[].text' "$(first k14-hosted)")
jq -c '.messages[0].content | map({type, len: (.text|length)})' "$(first k14-hosted)"
jq -r '.messages[0].content[0].text' "$(first k14-hosted)" | sed -E 's/[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+/<email>/g' | head -4
strings -n 8 ~/.local/share/claude/versions/2.1.333 | grep -oE "function RDt\(\)\{.{0,120}"
```
Output (cut to the lines that prove the result):
```
R1 part 2, k14-omlx-new: exit=0 (start 2026-12-01T22:05:07Z, end 22:05:12Z); {"apiKeySource":"none","skills":16,"plugins":4,"slash_commands":44}; {"tools":14,"tool_bytes":7592,"system_blocks":2,"system_bytes":6866,"msg0_bytes":124,"effort":"high","max_tokens":32000}; start: end:no_browser
R1 part 2, k14-omlx-home1: exit=0 (22:05:22Z to 22:05:27Z); hashes equal; {"apiKeySource":"none","skills":0,"plugins":4,"slash_commands":0}; {"tools":14,"tool_bytes":7592,"system_blocks":2,"system_bytes":4731,"msg0_bytes":124,"effort":"high","max_tokens":32000}; start: end:no_browser
R1 part 2, k14-omlx-new2: exit=0 (22:06:05Z to 22:06:08Z); {"apiKeySource":"none","skills":0,"plugins":4,"slash_commands":0}; {"tools":14,"tool_bytes":7592,"system_blocks":2,"system_bytes":4731,"msg0_bytes":124,"effort":"high","max_tokens":32000}; start: end:no_browser
R1 part 2, k14-omlx-home2: exit=0 (22:06:11Z to 22:06:14Z); hashes equal; the same counts as k14-omlx-new2; start: end:no_browser
R1 part 2, k14-hosted: exit=0 (22:06:23Z to 22:06:27Z); hashes equal; {"apiKeySource":"none","skills":0,"plugins":4,"slash_commands":0}; {"tools":14,"tool_bytes":7592,"system_blocks":4,"system_bytes":5010,"msg0_bytes":822,"effort":"medium","max_tokens":128000}; {"subtype":"success","num_turns":2,"duration_ms":3346}; start: end:no_browser
R1 part 2, k14-hosted, tool names: ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for"]
R1 part 2, the hashes before and after each default-home run: a31fe278... ~/.claude/settings.json (time 1796161811) and 32545e1d... ~/.claude.json (time 1796162427), the same in each file
R1 part 2, diff new / home1, the system text: only the lines of the section "# Memory" (in k14-omlx-new)
R1 part 2, diff new2 / home2: no line
R1 part 2, diff home2 / hosted, the system text: > x-anthropic-billing-header: cc_version=2.1.333.727; cc_entrypoint=sdk-cli; cch=00000; cc_prompt_id=<id>; cc_turn_origin=sdk; cc_prompt_index=0; cc_turn_index=1;   (and one empty line less)
R1 part 2, k14-hosted, first user message: [{"type":"text","len":640},{"type":"text","len":96}]
R1 part 2, its first block: <system-reminder> / As you answer the user's questions, you can use the following context: / # userEmail / The user's email address is <email> Use this email address only to identify the user, ...
function RDt(){if(s.ANTHROPIC_UNIX_SOCKET)return;return An()?.emailAddress??(V()&&_a()?s.CLAUDE_CODE_USER_EMAIL:void 0)}
```

### K15. The settings of one model request as each endpoint got it.
Result: live. The values are from the first request body of one run on each endpoint (the body capture of K16), and for oMLX also from its log.

| Setting | Hosted, `claude-sonnet-5-5` (the K2 run) | oMLX, `Inkling-2-Mini-oQ4e-mtp` (the K12 run) |
|---|---|---|
| `temperature` | not sent: the default of the endpoint applies | not sent; oMLX used 1.0 (the line `Sampling params:`; the entry of the model in `model_settings.json` has `temperature` 1.0, and the global value is 1.0 too) |
| `top_p` | not sent | not sent; oMLX used 0.95 (the global `sampling.top_p`) |
| `top_k` | not sent | not sent; oMLX used 0 (the global `sampling.top_k`) |
| output token limit | `max_tokens` 128000 | `max_tokens` 32000 (the default of Claude Code for an id that it does not know); oMLX used 32000 (`Sampling params: ... max_tokens=32000`: the request value wins over 32768) |
| context limit | not in the request; the `result` line has `contextWindow` 1000000 for the model | `CLAUDE_CODE_MAX_CONTEXT_TOKENS=1048576` of the run (K12); the `result` line has `contextWindow` 1048576; oMLX has `max_context_window` 1048576 for the model |
| thinking | `{"type":"adaptive","display":"updates"}`, and `output_config` `{"effort":"high"}`. The effort comes from the home of the person: `~/.claude/settings.json` has `effortLevel` `high` for `claude-sonnet-5-5`. With a new home the body of p3 (VM, 2.1.332) had `{"effort":"medium"}`; R1 has no hosted run with a new home (K14). Step R1, part 2 (the run `k14-hosted` of K14: the default home with the settings of the person removed, the form F): `{"type":"adaptive","display":"updates"}` and `{"effort":"medium"}`, with `max_tokens` 128000 and no `temperature`, `top_p`, or `top_k`: so with no setting of the person the `effort` is `medium`, the value of `cells.json`. | `{"type":"adaptive","display":"updates"}`, `{"effort":"high"}`, with a new home. oMLX maps `adaptive` to `enable_thinking: true` (`server.py:7876-7880`, code read), over the model setting `enable_thinking: false`. The model thinks: each answer of the run has a `thinking` block, and the stream has `thinking_tokens` lines. By H15 this model reasons with each setting, so `MAX_THINKING_TOKENS=0` (the documented lever, not tried) may not stop it. |

Both bodies also have `context_management` `{"edits":[{"type":"clear_thinking_20251015","keep":"all"}]}` and `stream: true`. Each request of 2.1.333 on the hosted endpoint has a key `thread`, and a later request has only the new messages. In the eager run the second request has no `tools` key. In the deferred run (K10) the second request, after `ToolSearch`, has `tools` again, with the found tool `mcp__lba__browser_status` added, and the third has none. So a reader of the settings or of the tools takes the first request of a run.
Kind: live; code read (the rules of oMLX); VM, no model (the effort with a new home, p3).
Date, versions: 2026-12-01 (step R1, 16:52Z and 17:03Z; part 2 22:06Z, the run `k14-hosted`), Claude Code 2.1.333, oMLX 0.8.3, models `claude-sonnet-5-5` (hosted) and `Inkling-2-Mini-oQ4e-mtp`.
Command:
```sh
for r in p3 p5; do jq -c '{model, max_tokens, temperature, top_p, top_k, thinking, output_config}' $VSPIKE/bodies-$r/*.request.json; done
# R1, 2026-12-01, remote Mac: the first request body of the K2 run (hosted) and of the K12 run (oMLX), and the oMLX lines of K12
for r in k2 k12; do f="$SPIKE/bodies-$r/$(jq -r '.request_file|split("/")|last' $SPIKE/bodies-$r/index.jsonl | head -1)"; jq -c '{model, max_tokens, temperature, top_p, top_k, thinking, output_config, stream}' $f; done
for r in k2 k12; do tail -1 $SPIKE/$r.jsonl | jq -c '.modelUsage[] | {contextWindow, maxOutputTokens}'; done
grep 'Sampling params:' $SPIKE/k12.omlx.log | head -1
grep 'Anthropic Messages request: model=Inkling-2-Mini-oQ4e-mtp' $SPIKE/k12.omlx.log | head -1
python3 -c "import json; print(json.load(open('/Users/cleo/.claude/settings.json'))['modelSettings']['claude-sonnet-5-5'])"
for f in $SPIKE/bodies-k2/*.request.json; do jq -c '{tools: (.tools|length), messages: (.messages|length), thread: has("thread")}' $f; done
```
Output (cut to the lines that prove the result):
```
{"model":"claude-sonnet-5-5","max_tokens":128000,"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","display":"updates"},"output_config":{"effort":"medium"}}
{"model":"Qwen3.8-27B-MLX-4bit","max_tokens":32000,"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","display":"updates"},"output_config":{"effort":"high"}}
R1, k2: {"model":"claude-sonnet-5-5","max_tokens":128000,"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","display":"updates"},"output_config":{"effort":"high"},"stream":true}
R1, k12: {"model":"Inkling-2-Mini-oQ4e-mtp","max_tokens":32000,"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","display":"updates"},"output_config":{"effort":"high"},"stream":true}
R1, k2: {"contextWindow":1000000,"maxOutputTokens":128000}
R1, k12: {"contextWindow":1048576,"maxOutputTokens":32000}
R1: 2026-12-01 09:03:29,963 - omlx.server - DEBUG - [-] - Sampling params: temperature=1.0, top_p=0.95, top_k=0, repetition_penalty=1.0, min_p=0.0, presence_penalty=0.0, frequency_penalty=0.0, max_tokens=32000, xtc_probability=0.0, xtc_threshold=0.1 (model: Inkling-2-Mini-oQ4e-mtp)
R1: 2026-12-01 09:03:29,963 - omlx.server - DEBUG - [-] - Anthropic Messages request: model=Inkling-2-Mini-oQ4e-mtp, messages=2, stream=True, max_tokens=32000
R1: {'effortLevel': 'high'}
R1, the two request files of k2: {"tools":0,"messages":1,"thread":true} and {"tools":15,"messages":2,"thread":true}
R1 part 2, k14-hosted (sumreq of K14): {"model":"claude-sonnet-5-5","max_tokens":128000,"thinking":{"type":"adaptive","display":"updates"},"output_config":{"effort":"medium"},...}; the result line: {"contextWindow":1000000,"maxOutputTokens":128000}
(the two lines above the R1 lines are of p3 and p5, VM, 2.1.332, with a new home)
```

### K16. Where the full `tools` array of the first model request can be read.
Result: live. Each of the four places has a source, the body capture of Claude Code, and R1 has the count of each:

| Place | Command | R1, 2026-12-01 (Claude Code 2.1.333) | Phase V (VM, 2.1.332) |
|---|---|---|---|
| `hosted`, `eager` | run with `CLAUDE_CODE_ENABLE_TELEMETRY=1 OTEL_LOGS_EXPORTER=otlp OTEL_EXPORTER_OTLP_PROTOCOL=http/json OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 OTEL_LOG_RAW_API_BODIES=file:$SPIKE/bodies-<run>` (the closed port, so that no log event leaves the Mac), then `jq -c '.tools' "$SPIKE/bodies-<run>/$(jq -r '.request_file\|split("/")\|last' $SPIKE/bodies-<run>/index.jsonl \| head -1)"` | k2: 15 entries, 8061 bytes as compact JSON: the 13 LBA tools, `DeferredToolPlaceholder`, and `advisor` (with the home of the person). Part 2, k14-hosted (the form F of K14, with `CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1`): 14 entries, 7592 bytes, the same entries as on oMLX | p3: 14 entries, 7592 bytes |
| `hosted`, `deferred` | the same, with `--tools ToolSearch` | k10-deferred: 3 entries (`DeferredToolPlaceholder`, `ToolSearch`, `advisor`), 1763 bytes | p4: 2 entries, 1642 bytes |
| `omlx`, `eager` | the same body capture, with the K12 form. (A second source, not used: oMLX at the log level `trace`, `OMLX_LOG_LEVEL=trace` or `server.log_level: "trace"` or `--log-level trace`; `settings.py:1276-1277`, `:1774`, which logs `Incoming POST /v1/messages — body: <json>`, `server.py:1278-1335`. It needs a change of the server of the person.) | k12: 14 entries, 7592 bytes: the 13 LBA tools and `DeferredToolPlaceholder` | p5: 14 entries, 7592 bytes |
| `omlx`, `deferred` | the same, with `--tools ToolSearch` | k16-omlx-deferred: 2 entries (`DeferredToolPlaceholder`, `ToolSearch`), 1642 bytes | p6: 2 entries, 1642 bytes |

The body capture is in the vendor documents: "`OTEL_LOG_RAW_API_BODIES` | Emit Anthropic Messages API request and response JSON as `api_request_body` / `api_response_body` log events. Set to `1` for inline bodies truncated at the content limit, or `file:<dir>` to write untruncated bodies to disk and emit a `body_ref` path instead." (https://code.claude.com/docs/en/env-vars, and https://code.claude.com/docs/en/monitoring-usage, read 2026-11-26). It needs `CLAUDE_CODE_ENABLE_TELEMETRY=1` and a logs exporter. In step R1 the folder of a run has `<uuid>.request.json` for each request, `req_<id>.response.json` (hosted) or `<uuid>.response.json` (oMLX) for each answer, and `index.jsonl` with one line for each request in the order of the run (`timestamp`, `request_file`, `response_file`, `model`, and on the hosted endpoint `request_id`). The first line of `index.jsonl` names the first request; the form `ls -tr ... | head -1` of Phase V gives the same file in these runs. On the hosted endpoint a later request of a run can have no `tools` key (K15), so the first request is the one to read. A body holds the whole conversation, so the folder of a run is kept like the other run files. The `system`/`init` line gives the tool names only (K2), and it is no proof of the mode (K10). The entry `advisor` is no LBA tool and no tool of the client: it is a server tool entry (`{"type":"advisor_20260301","name":"advisor","model":"claude-opus-5-5","defer_loading":true}`) that 2.1.333 adds on the hosted endpoint with the login of the person. Whether a run with a new home has it is not measured (K14). Step R1, part 2: the variable `CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1` removes it, and the first hosted request of the form F of K14 then has the 14 entries and 7,592 bytes of the oMLX place.
Kind: live; vendor documents; code read (oMLX).
Date, versions: 2026-12-01 (step R1, 16:52Z to 17:04Z; part 2 22:06Z), Claude Code 2.1.333, oMLX 0.8.3, lba 8e52a83 (part 2: e687d49), models `claude-sonnet-5-5` (hosted) and `Inkling-2-Mini-oQ4e-mtp`.
Command:
```sh
for r in p3 p4 p5 p6; do f=$(ls -tr $VSPIKE/bodies-$r/*.request.json | head -1); echo "$r $(jq '.tools | length' $f) $(jq -c '.tools' $f | tr -d '\n' | wc -c)"; done
# R1, 2026-12-01, remote Mac: the four runs with the body capture (K2, K10, K12, and the K12 form with --tools ToolSearch and a new home, > $SPIKE/k16-omlx-deferred.jsonl)
for r in k2 k10-deferred k12 k16-omlx-deferred; do f="$SPIKE/bodies-$r/$(jq -r '.request_file|split("/")|last' $SPIKE/bodies-$r/index.jsonl | head -1)"; echo "$r $(jq '.tools | length' $f) $(jq -c '.tools' $f | tr -d '\n' | wc -c)"; done
tail -1 $SPIKE/k16-omlx-deferred.jsonl | jq -c '{subtype, num_turns, result}'; jq -r '.event + ":" + (.code // "")' $SPIKE/k16-omlx-deferred.audit.jsonl
# R1, part 2, 2026-12-01: the same line for the run k14-hosted of K14 (the hosted place, eager, in the form F)
```
Output (cut to the lines that prove the result):
```
p3 14 7592
p4 2 1642
p5 14 7592
p6 2 1642
R1: k2 15 8061
R1: k10-deferred 3 1763
R1: k12 14 7592
R1: k16-omlx-deferred 2 1642
R1 part 2: k14-hosted 14 7592
R1, k16-omlx-deferred: exit=0 (start 2026-12-01T17:03:57Z, end 17:04:08Z); {"subtype":"success","num_turns":4,"result":"`no_browser`"}; audit: start: and end:no_browser
```

### Facts of step R1 for step R2 (Claude Code)

Step R1 changed none of these files. Each row has the live fact, its block, and each value of Phase V that it touches. The person answers on the rows marked "decision" before the patch of step R2. Note of 2026-12-01 (step R2, part 1, of #384): the patch of part 1 made each change of this table that needs no hosted run and no decision of the person, and it renamed the cell ids to `hermes-inkling` and `claude-inkling`. The rows of H8 and H9 (the T9 form), H12, hosted H13, K14, K15, and K16 wait for part 2. Each line number of this table is of the tree at 0015f77, before that patch. Note of 2026-12-01 (step R2, part 2): part 2 measured K14, K15, and K16 in the form of the answer A2; the rows of K14, K15, and K16 say what changed, and the row of K14 waits for the person.

| Fact of step R1 | Block | Value of Phase V that it changes |
|---|---|---|
| The local model is `Inkling-2-Mini-oQ4e-mtp` (ruling of 2026-12-01), and the cell is "possible" with it. The text that oMLX logs for the served model through Claude Code is `Inkling-2-Mini-oQ4e-mtp` (the line `Anthropic message: model=<served>`). | K12, K13 | `test/acceptance/m3/cells.json:12` (`model`, and `served_expect` `null`); `test/acceptance/M3.md:37`, `:43`, `:456`; `test/README.md:1317`; `docs/M3_PROJECT_PLAN.md:106`, `:332`. Decision: the cell id `claude-qwen`. |
| The context limit of the model is 1,048,576 tokens. Claude Code sent `max_tokens` 32000, `thinking` `{"type":"adaptive","display":"updates"}`, and `effort` `high`, and oMLX used `temperature` 1.0, `top_p` 0.95, `top_k` 0. The model thinks. | K12, K15 | `test/acceptance/m3/cells.json:15` (`context_limit` 262144; the other values of `sampling` hold); `test/acceptance/M3.md:43`, `:47`. |
| `omlx launch claude` sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW` only for a window from 100,000 to 1,000,000. The window of the model is 1,048,576, and the K12 run did not set the variable. | K12 | `test/acceptance/m3/clients/claude/client.json:38` (the template sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW` to `$sampling_context_limit` for each model). |
| No context limit or memory limit refusal was met through Claude Code. | K12 | `test/acceptance/m3/cells.json:14` and `:19` (`limit_texts`): no change from a run. |
| Decision: a run with a new home has no credential, and neither `CLAUDE_CODE_OAUTH_TOKEN` nor `ANTHROPIC_API_KEY` is set on the remote Mac. The file `~/.claude/.credentials.json` is not the login in use. So the cell `claude-sonnet` cannot run through the runner until the person exports one of the two variables, and the K14 run with a credential form is not done. The hosted runs of R1 used the subscription login of the person in `~/.claude` (each run that got an answer has a `rate_limit_event` line of that login). | K1, K14 | `test/acceptance/m3/clients/claude/client.json:6` (`CLAUDE_CONFIG_DIR` `$home`) and `:50` (`pass_env`): no change of the file, but the variable must exist in the shell of each step with a `claude-sonnet` run. Part 2 (answer A2: the CLI login, no API key): the form F of K14 (the default home, `--setting-sources ""`, `--disable-slash-commands`, and three variables) gives the audit line pair and changes no file of the person, but its first request has the email block of the login, which no flag removes. Decision of the person: (a) a login in a fixed runner home, (b) `claude setup-token`, or (c) F with the email block accepted. No change of the template until then. Part 3 (2026-12-01): option (c), by the orchestrator under the authority of the person; the template has F, `CLAUDE_CONFIG_DIR` only for `omlx`, no `pass_env` for `hosted`, and `keep`. |
| The served model of the hosted endpoint is `claude-sonnet-5-5` in `message.model` of an `assistant` line; an error line has `<synthetic>`. | K13 | `test/acceptance/m3/cells.json:17` (`served_expect` `null`); `test/acceptance/M3.md:44`. `test/acceptance/m3/clients/claude/client.json:62` reads this key and skips `<synthetic>`: no change. |
| The `effort` of a hosted request is `high` with the home of the person and was `medium` with a new home in the VM (2.1.332). R1 has no hosted run with a new home. | K15 | `test/acceptance/m3/cells.json:21` (`effort` `medium` of `claude-sonnet`): not confirmed live; the first run of the cell with a new home confirms it. Part 2: the run `k14-hosted` (no setting of the person) sends `medium`: the value holds, no change. |
| On oMLX each `assistant` line has `message.usage.input_tokens` 0 and `null` for the two cache keys. The prompt size of a request is in the oMLX line `Added request <id> with <n> prompt tokens`, and in the `usage` of the answer body. | K5, K12 | `test/acceptance/m3/clients/claude/client.json:71-72` (`prompt_size` reads the three keys of the `assistant` lines): it gives 0 for the cell with the local model. |
| The first hosted request has 15 tool entries and 8,061 bytes with the home of the person (the entry `advisor` is new); deferred has 3 entries and 1,763 bytes. On oMLX: 14 and 7,592, and 2 and 1,642, as in the VM. A later request of a hosted run can have no `tools` key. | K10, K16 | `test/acceptance/M3.md:357` (14 entries and 7,592 bytes for the hosted place). `investigate clientsize --prefix mcp__lba__` (#353) must not count `DeferredToolPlaceholder` and `advisor` as LBA tools. Part 2: with `CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1` (the form F of K14) the hosted eager request has 14 entries and 7,592 bytes, as on oMLX; `test/acceptance/M3.md:357` has the numbers. |
| Claude Code is 2.1.333. | K1 | `test/acceptance/M3.md:36` (2.1.332). |
| Claude Code sends an MCP progress token, and it reads the `timeout` key of a server entry. `MCP_TOOL_TIMEOUT=10000` and `"timeout": 10000` each end a silent call after 10 s; `MCP_TOOL_TIMEOUT=10000` also ends an LBA call that waits on a prompt and sends progress (step R6 of #384, 2026-12-02). A call of 150 s does not move to the background in a `-p` run. | K6, K7 | `test/acceptance/m3/clients/claude/client.json:70` (`tool_timeout` with `MCP_TOOL_TIMEOUT`) and `:7` (`CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS` 0): no change. `BROWSER_AGENT_SPEC.md:116`: the correction sentence of K6. |
| `required` reaches LBA 4 times (the lens expected a stop by the client), and `variant` gives the whole T9 sequence. `type` was stopped by the client, because the model wrote an input that is no JSON. | K9 | `test/acceptance/m3/cells.json:13` and `:18` (`t9_task` `t9-variant`): no change. |
| Confirmed with no change: the modes (`--tools ""` and `--tools ToolSearch`), the allowed tools pattern `mcp__lba__*`, the lines `Anthropic Messages request: model=`, `POST /v1/messages → ([0-9]{3}): `, and `Anthropic message: model=([^,]+),`, the refusal form `{"type":"result","is_error":true}` with `api_error_status`, the keys of a tool call and of a tool result, the body capture with the fixed `OTEL_*` values, the exit code 143 after SIGTERM, and no `lba mcp` after a run (so no stop command). | K2, K3, K5, K10, K11, K13, K16 | `test/acceptance/m3/clients/claude/client.json:2-4`, `:10-13`, `:21-22`, `:43-46`, `:54`, `:59`, `:61`, `:64-68`: no change. |
