# M3 spikes

This file is the record of the two client spikes of M3: Hermes (#348, the section `## Hermes`) and Claude Code (#349, the section `## Claude Code`). Each fact has one block with its result, its kind, the date and the versions, the command, and the output lines that prove it. A fact has the kind "live" when a run on the remote Mac (plan D13) measured it, and "code read" when a read of the source settled it. By the ruling of the person of 2026-11-26 (R28, #384), Phase V builds this record in the tart VM, where no client, no oMLX, and no model can run. So each fact that a code read or a VM step with no model can give has the kind "code read, provisional", and each part that needs a live run reads "deferred to Phase R (#384, R1)" with the command that R1 runs. Step R1 replaces each provisional value with a live one, and step R2 fixes each value that R1 changes. The record holds no key and no token, and it stops a process only by its pid.

## Hermes

The sources of this section, read on 2026-11-26 in the tart VM:

- Hermes, revision `ae2a81c` (`ae2a81ccc00e9b7c06301523e5bb09608397149c`, 2026-11-16). The checkout is `/Users/cleo/hermes/src/hermes-agent` on the remote Mac (`/Volumes/My Shared Files/cleo/hermes/src/hermes-agent` in the VM). Its `HEAD` is `8fc0374447`, 2,818 commits after `ae2a81c`, and several files differ, so each read goes through `git show ae2a81c:<file>`. The checkout is a partial clone (`origin ... [blob:none]`), so each read has `--no-lazy-fetch`: a lazy fetch would write into the checkout of the person. All blobs of `ae2a81c` are present (a `git archive` of it exits 0 with no fetch).
- oMLX 0.8.3, the installed package `/Users/cleo/.local/share/omlx/venv/lib/python3.12/site-packages/omlx` (`omlx-0.8.3.dist-info`), and `~/.omlx/settings.json`, `~/.omlx/model_settings.json`, and `~/.omlx/logs/` of the remote Mac, read only. The keys of the `auth` block of `settings.json` are not copied here.
- `lba` at `534d565` (the base of this branch), built with the tag `lbatest` (`make gate-lba`).

The code-read commands use these names. `hs` prints `<line>: <text>`, and each output line below puts the file in front, as `<file>:<line>:` at `ae2a81c` (Hermes) or in oMLX 0.8.3.

```sh
HERMES_SRC=/Users/cleo/hermes/src/hermes-agent
OMLX_SRC=/Users/cleo/.local/share/omlx/venv/lib/python3.12/site-packages/omlx
hs() { git --no-lazy-fetch -C "$HERMES_SRC" show "ae2a81c:$1" | awk -v r="$2" 'BEGIN{split(r,a,",")} NR>=a[1] && NR<=a[2] {print NR": "$0}'; }
# usage: hs tools/mcp_tool_schema.py 176,187
```

### Setup for step R1

Each command of a live part below runs on the remote Mac, one live run at a time (plan rule R7), in a shell with these names:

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

The two Hermes homes. `$SPIKE/home-deferred/config.yaml` has no `tools.tool_search` key, so the default `enabled: "auto"` applies (H6):

```yaml
model:
  default: "Qwen3.8-27B-MLX-4bit"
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

Before each run with the local model, `curl -s http://127.0.0.1:8000/v1/models` lists `Qwen3.8-27B-MLX-4bit`.

After each run, stop the gateway of the home, so that the next run gets its own `lba mcp` (H7), check that no `lba mcp` of the spike stays, and move the logs of the run, so that the next run starts with no `in.jsonl`, `out.jsonl`, or `audit.jsonl` lines:

```sh
gwpid() { jq -r 'if type == "object" then .pid else . end' "$1/gateway.pid" 2>/dev/null; }   # the pid in gateway.pid of the home $1
spikeps() {   # the processes of the spike only: the tagged lba, the tee scripts, the fake server, and the gateway pid $1
  ps -axo pid,ppid,etime,command | grep -E '[/]test/gate/bin/lba mcp|[/]lba-m3-spike/(tee-lba\.sh|tee-fake\.sh|fakeserver)'
  [ -n "$1" ] && ps -o pid=,ppid=,etime=,command= -p "$1"
}
stopgw() { p=$(gwpid "$1"); HERMES_HOME="$1" "$H" gateway stop -y; sleep 3; spikeps "$p"; }
keep() {   # move the logs of the run to $SPIKE/<name>.in.jsonl, <name>.out.jsonl, and <name>.audit.jsonl
  for f in in out; do if [ -f "$SPIKE/$f.jsonl" ]; then mv "$SPIKE/$f.jsonl" "$SPIKE/$1.$f.jsonl"; fi; done
  if [ -f "$SPIKE/root/state/audit.jsonl" ]; then mv "$SPIKE/root/state/audit.jsonl" "$SPIKE/$1.audit.jsonl"; fi
}
# usage: stopgw "$SPIKE/home-deferred"; keep h2   (stopgw prints no line when all are gone)
firstdump() { find "$1/sessions" -name 'request_dump_*.json' 2>/dev/null | sort | head -1; }   # the first request dump of the home $1 (H16); no glob, so no "no matches found"
```

`gateway stop` needs `-y`: without it, a gateway with live work (a turn that goes on after the client ended, as in H11) asks y/N on a terminal, and with no terminal it exits 1 and stops nothing (`hermes_cli/gateway_lifecycle_guards.py:111-127`). The `ps` patterns name the paths of the spike, because the person's own `lba mcp` daemons and Hermes gateways run on the same Mac, and the command of a gateway does not name its home (`hermes_cli/gateway_runtime_start.py:93-94`), so the gateway is found by the pid in its `gateway.pid`. If a line stays, stop that process by its pid only (`kill -TERM <pid>`), and record the line.

The hosted key (H12). The person exports `OPENROUTER_API_KEY` by hand on the remote Mac (decision `hermes_hosted_credential` = `openrouter`). No command of this record prints it: the check is `test -n "$OPENROUTER_API_KEY" && echo set || echo empty`.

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

Result: the build and the turn: deferred to Phase R (#384, R1). Code read, provisional: (1) `ae2a81c` needs Python 3.14: each core dependency has the marker `python_version >= '3.14'`, so an install into an older Python gets none of them; (2) the MCP client is the extra `mcp` (`mcp==2.3.0`), so the install names `[mcp]`; (3) the program is `hermes = "hermes_cli.main:main"`; (4) the build source is a `git archive` of `ae2a81c` into `$SPIKE`, so the checkout of the person does not move. The archive carries the commit id, which `git get-tar-commit-id` prints. The criterion of the issue checks `git -C /Users/cleo/hermes/src/hermes-agent rev-parse --short HEAD`, which prints `8fc0374447`, and it can print `ae2a81c` only if the checkout moves, which #384 forbids. So R1 checks the id of the archive, and that `HEAD` did not move. (5) No Nous sign-in is needed for a custom endpoint: the order of the provider choice puts `model.provider` of `config.yaml` second, after a key or a URL on the command line. A custom endpoint with no key gets the placeholder key `no-key-required`. oMLX on the remote Mac binds `127.0.0.1` and has `auth.skip_api_key_verification: true`, and with both it skips the key check. So `model.api_key` is not needed.
Kind: code read, provisional (the build and the turn: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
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
# R1: the build (proposed; the record keeps the commands that worked)
mkdir -p "$SPIKE/hermes-ae2a81c"
git --no-lazy-fetch -C "$HERMES_SRC" archive ae2a81c | tar -x -C "$SPIKE/hermes-ae2a81c"
git --no-lazy-fetch -C "$HERMES_SRC" archive ae2a81c | git get-tar-commit-id     # ae2a81ccc00e9b7c06301523e5bb09608397149c
git -C "$HERMES_SRC" rev-parse --short HEAD                     # still 8fc0374447
cd "$SPIKE/hermes-ae2a81c" && UV_PROJECT_ENVIRONMENT="$SPIKE/venv" ~/.local/bin/uv sync --frozen --no-dev --extra mcp --python 3.14
"$SPIKE/venv/bin/python" --version
"$H" --version
# R1: the turn with only the custom endpoint (H2 runs it)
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
```

### H2. The one-shot command form, with LBA as the only MCP server and one tool call

Result: code read, provisional: `HERMES_HOME=<home> "$H" chat -Q -q "<prompt>" -t lba --max-turns 6 --format stream-json` is a valid one-shot form. `-Q` and a stdio that is not a terminal each imply `--oneshot`, so `--oneshot` is not needed. `--format stream-json` implies `--quiet`. `-t lba` alone is accepted: a configured MCP server counts as a known toolset by its bare key and by `mcp-lba`, before its first connect. The turn runs in a gateway of the home: `--format stream-json` uses the transport client, and the text form uses the classic CLI with a gateway-backed agent (H7). The LBA side, from the VM step: a `browser_status` call with no browser ends `no_browser` after about 1 s, with one `start` line and one `end` line in `$LBA_TEST_ROOT/state/audit.jsonl`, and the real state folder got no file. The run through Hermes: deferred to Phase R (#384, R1).
Kind: code read, provisional (the run: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs hermes_cli/_parser.py 239,242; hs hermes_cli/_parser.py 250,253; hs hermes_cli/_parser.py 275,279; hs hermes_cli/_parser.py 303,304
hs hermes_cli/toolset_validation.py 92,94; hs gateway/session_policy.py 683,688; hs hermes_cli/main.py 1524,1528
# R1
wc -c "$HOME/Library/Application Support/lba/audit.jsonl"      # before
HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Call the tool browser_status one time. Then reply with the code of its result." -t lba --max-turns 6 --format stream-json > "$SPIKE/h2.jsonl"; echo "exit=$?"
grep '"tool":"browser_status"' "$SPIKE/root/state/audit.jsonl"
wc -c "$HOME/Library/Application Support/lba/audit.jsonl"      # after: the same size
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
```

### H3. The client name that Hermes sends in `initialize`, and the `client` value of the audit lines

Result: code read, provisional: Hermes sends `clientInfo` `{"name": "hermes-agent", "version": <the base version of Hermes>}`. That is the name that Hermes sends by itself. With `args: ["--client-name", "hermes"]` in the entry, LBA writes `client` `hermes` (the flag of `lba mcp` wins over `clientInfo`, spec section 17.1). With the tee script, the `client_path` of the audit lines is the shell of the script (`/bin/bash` in the VM step), not the Hermes process. The grid does not use either name: the templates of #352 pass `--client-name <cell>`. The two runs: deferred to Phase R (#384, R1).
Kind: code read, provisional (the two runs: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs tools/mcp_tool_transport.py 191,195
# R1, run 1: the entry as in the setup (args: [])
HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Call the tool browser_status one time. Then reply with the code of its result." -t lba --max-turns 6 > "$SPIKE/h3-a.txt"; echo "exit=$?"
grep -o '"clientInfo":{[^}]*}' "$SPIKE/in.jsonl"; jq -r '.client + " " + .client_path' "$SPIKE/root/state/audit.jsonl" | sort -u
stopgw "$SPIKE/home-deferred"; keep h3-a
# R1, run 2: the entry with args: ["--client-name", "hermes"], then the same commands, with keep h3-b
```

Output (cut to the lines that prove the result):

```text
tools/mcp_tool_transport.py:191:         if _core._client_session_accepts("client_info"):
tools/mcp_tool_transport.py:192:             # Servers key logs/behaviour on clientInfo; the SDK default is "mcp"/"0.1.0".
tools/mcp_tool_transport.py:195:             kwargs["client_info"] = Implementation(name="hermes-agent", version=get_version_info().base_version)
VM step, audit.jsonl: "client":"vm-probe","client_path":"/bin/bash"
```

### H4. Whether Hermes sends an MCP progress token (C2)

Result: code read, provisional: yes, in both output formats, because both run the turn in the gateway. The gateway attaches the tool progress callback on each turn ("ALWAYS attached"). The executor binds a progress relay for each tool call when the agent has that callback. The MCP handler reads the relay and passes it to `session.call_tool` as `progress_callback`, and "a progress callback makes the SDK send `_meta.progressToken`". Two links are not certain from this read: the gateway clears the callback for a turn with `mute_notification_reply` (`gateway/run_turn_runner.py:590-593`), and the mcp 2.3.0 SDK that sends the token is not in the checkout. This fact disagrees with the spec (the anchor `wait-progress`, `BROWSER_AGENT_SPEC.md:1344`, and the notes at `:116` and `:709`). It is not certain, so Phase V changes no spec line, and step R2 adds the correction if R1 shows the token. The counts: deferred to Phase R (#384, R1).
Kind: code read, provisional (the counts: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs gateway/run_turn_runner.py 529,531; hs gateway/run_turn_runner.py 590,593
hs agent/tool_executor.py 753,756; hs agent/tool_progress_relay.py 48,55
hs tools/mcp_tool_handlers.py 620,623; hs tools/mcp_tool_handlers.py 876,881; hs tools/mcp_tool_handlers.py 895,896
# R1, the stream-json format: the input of the run of H2, which keep h2 moved
grep -c progressToken "$SPIKE/h2.in.jsonl"; grep '"tools/call"' "$SPIKE/h2.in.jsonl" | head -1
# R1, the text format
HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Call the tool browser_status one time. Then reply with the code of its result." -t lba --max-turns 6 > "$SPIKE/h4-text.txt"; echo "exit=$?"
grep -c progressToken "$SPIKE/in.jsonl"; grep '"tools/call"' "$SPIKE/in.jsonl" | head -1
stopgw "$SPIKE/home-deferred"; keep h4-text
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
```

A design fact for the person, not a change: if R1 shows the token, the daemon's progress each 5 s reaches Hermes, and the join and the kept answer (plan D9 of M2.2) are no longer the only cover for a Hermes retry after a prompt.

### H5. Whether Hermes drops or renames an LBA tool (C3), and the name that the model sees for each tool

Result: code read, certain for the registration: none dropped by a name match. Hermes registers each MCP tool as `mcp__<server>__<tool>` (each character outside `[A-Za-z0-9_]` becomes `_`, and a name over 64 characters gets a hash end), and the check for a built-in owner runs on that name. No built-in tool has a name that starts with `mcp__`, so no LBA tool can match one. The built-in browser toolset of `ae2a81c` owns `browser_exec`, `browser_cdp`, `browser_dialog`, and `browser_vault`. LBA answers `initialize` with only the capability `tools` (VM step), so Hermes adds none of its utility tools (`list_resources`, `read_resource`, `list_prompts`, `get_prompt`, and the three event tools) for `lba`: each is gated on its capability. The spec line of the anchor `hermes-names` (`BROWSER_AGENT_SPEC.md:315`) has the correction sentence of 2026-11-26. The list that the model gets: deferred to Phase R (#384, R1). The first line of `--format stream-json` is no source for it: the `system/init` line has only `model` and `session_id` (`hermes_cli/stream_json.py:44`). R1 reads the model list from the request dump of H16, in eager mode, and runs `hermes mcp test lba` beside it.
Kind: code read (the registration); provisional for the model list (deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs tools/mcp_tool_schema.py 176,187; hs tools/mcp_tool_schema.py 232,236; hs tools/mcp_tool_registration.py 301,303
hs tools/mcp_tool_registration.py 374,386; hs tools/mcp_tool_schema.py 336,339; hs toolsets.py 17,19
# R1, eager mode (the request dump of H16 holds the tools array)
HERMES_DUMP_REQUESTS=1 HERMES_HOME="$SPIKE/home-eager" "$H" chat -Q -q "Call the tool browser_status one time. Then reply with the code of its result." -t lba --max-turns 6 --format stream-json > "$SPIKE/h5.jsonl"; echo "exit=$?"
jq -r 'select(.result.tools != null) | .result.tools[].name' "$SPIKE/out.jsonl"
jq -r '.request.body.tools[].function.name' "$(firstdump "$SPIKE/home-eager")"
HERMES_HOME="$SPIKE/home-eager" "$H" mcp test lba
stopgw "$SPIKE/home-eager"; keep h5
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
```

The 13 names side by side. The left column is measured (the `tools/list` reply of the VM step). The right column is the name that `mcp_prefixed_tool_name("lba", <tool>)` gives (code read). The column of the names in the first model request is empty until R1.

| `tools/list` (VM step) | Hermes registry name (code read) | First model request, eager (R1) |
|---|---|---|
| `act` | `mcp__lba__act` | deferred |
| `browser_launch` | `mcp__lba__browser_launch` | deferred |
| `browser_status` | `mcp__lba__browser_status` | deferred |
| `find` | `mcp__lba__find` | deferred |
| `hand_over` | `mcp__lba__hand_over` | deferred |
| `navigate` | `mcp__lba__navigate` | deferred |
| `page_text` | `mcp__lba__page_text` | deferred |
| `read_page` | `mcp__lba__read_page` | deferred |
| `tab_add` | `mcp__lba__tab_add` | deferred |
| `tab_close` | `mcp__lba__tab_close` | deferred |
| `tab_list` | `mcp__lba__tab_list` | deferred |
| `tab_open` | `mcp__lba__tab_open` | deferred |
| `wait_for` | `mcp__lba__wait_for` | deferred |

### H6. The config of eager mode and of deferred mode, and what the model gets in each

Result: code read, provisional: deferred mode is the default. `tools.tool_search.enabled` defaults to `"auto"`, which acts as `"on"`: the bridge is on when one deferrable tool exists, and each MCP tool is deferrable. In deferred mode the model gets the bridge tools `tool_search`, `tool_describe`, and `tool_call` in place of the 13 LBA tools. `tool_search` and `tool_describe` read the local catalog of the registry, so they do not reach LBA. A `tool_call` is checked against the schema of the named tool (H8) and then dispatched as that tool, so each `tool_call` that passes gives one audit line pair. Eager mode is `tools.tool_search.enabled: "off"`, and the model then gets each tool by its own name. The two config texts are in "Setup for step R1". The names in the `tool_use` lines of one run in each mode: deferred to Phase R (#384, R1).
Kind: code read, provisional (the `tool_use` names: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs hermes_cli/config_defaults.py 1935,1944; hs tools/tool_search.py 1,7; hs tools/tool_search.py 153,165; hs tools/tool_search.py 207,216
hs tools/tool_search_catalog.py 18,21; hs agent/tool_executor.py 408,425
# R1, each mode: the run of H2 with the home of the mode, then
jq -r 'select(.type=="tool_use") | .name' "$SPIKE/h6-<mode>.jsonl"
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
```

### H7. Whether an `lba mcp` stays after a run, for how long, and which command stops the gateway of one home

Result: code read, provisional: an `lba mcp` stays after a run. A `chat -q` client finds the gateway of its home, or starts one in the background with `--idle-exit` and with its own environment. The gateway connects the MCP servers itself, and so it starts `lba mcp` and keeps it while it runs. It ends itself when it has no client and no work for `gateway.unmanaged_idle_exit_seconds`, default 600 s (0 turns the idle exit off). So a second run with the same `HERMES_HOME` within that time uses the same gateway and the same `lba mcp`, and the loop counts of the daemon carry over (C7). A run with a new `HERMES_HOME` starts a new gateway and a new `lba mcp`. The gateway writes `$HERMES_HOME/gateway.pid`, and `hermes gateway stop -y` stops the gateway of the home in `HERMES_HOME` (without `-y` it refuses while the gateway has live work, `hermes_cli/gateway_lifecycle_guards.py:97-127`). The steps that give one `lba mcp` for each run (plan 5.2, rule 1): stop the gateway of the home after each run (`stopgw` in the setup), and check that the `ps` command prints no line. A second fact for the other facts: the gateway takes the environment of the client that started it, so a variable exported later (the key of H12, `HERMES_DUMP_REQUESTS` of H16) reaches it only after a stop. The `ps` lines of the three cases, and the check after the stop: deferred to Phase R (#384, R1).
Kind: code read, provisional (the `ps` lines: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs gateway/run_idle_exit.py 1,7; hs gateway/run_idle_exit.py 32,32; hs gateway/run_idle_exit.py 41,54
hs hermes_cli/gateway_client.py 357,361; hs hermes_cli/gateway_runtime_start.py 93,98
hs hermes_cli/subcommands/gateway.py 181,184; hs gateway/status.py 309,310
# R1, case 1 (first run), case 2 (same home), case 3 (new home: $SPIKE/home-new with a copy of config.yaml only)
HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Call the tool browser_status one time. Then reply with the code of its result." -t lba --max-turns 6 > "$SPIKE/h7-1.txt"; echo "exit=$?"
sleep 5;  spikeps "$(gwpid "$SPIKE/home-deferred")"; ls "$SPIKE/root/state/sock/"
sleep 55; spikeps "$(gwpid "$SPIKE/home-deferred")"
# the same two checks after case 2 and after case 3 (with the home of the case), then:
stopgw "$SPIKE/home-deferred"; stopgw "$SPIKE/home-new"; keep h7     # stopgw prints no line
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
```

### H8. Which malformed call reaches LBA in each mode (C8)

Result: code read, provisional: in deferred mode (the default) `variant` reaches LBA, and `required` and `type` are stopped by the client. In eager mode all three reach LBA. So the first shape in the order `variant`, `required`, `type` that reaches LBA in the default mode is `variant` (provisional). The reasons: for an MCP tool, the argument check of the registry refuses only a name that a closed schema does not declare (each LBA schema is closed, so an undeclared argument is stopped in both modes, as the issue says); it checks no required field and no type of an MCP tool. Before that, the coercion turns `"42"` into `42` for an integer field, and it keeps `"ten"` as it is. In deferred mode a `tool_call` first gets a check of the required fields, and then a JSON Schema check of the coerced arguments (`jsonschema` comes with `mcp==2.3.0`). The counts of `bad_args` and `repeated_failure` end lines of the six runs, and the text that Hermes gave the model: deferred to Phase R (#384, R1). When a shape reaches LBA 4 times, the VM step shows what LBA gives: 3 `bad_args` end lines, then 1 `repeated_failure` end line.
Kind: code read, provisional (the six runs: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565

| Shape | Call | Eager mode | Deferred mode (default) |
|---|---|---|---|
| `variant` | `act` with `{"tab_id": 1, "action": "click"}` | reaches LBA (code read, provisional); counts: deferred (R1) | reaches LBA (code read, provisional); counts: deferred (R1) |
| `required` | `read_page` with `{"tab_id": 1}` | reaches LBA (code read, provisional); counts: deferred (R1) | the client stopped it (code read, provisional): "tool_call to 'mcp__lba__read_page' is missing required argument(s): filter. The tool was NOT invoked."; counts: deferred (R1) |
| `type` | `read_page` with `{"tab_id": 1, "filter": "interactive", "max_items": "ten"}` | reaches LBA (code read, provisional); counts: deferred (R1) | the client stopped it (code read, provisional): "tool_call to 'mcp__lba__read_page' failed argument validation at arguments.max_items (type): 'ten' is not of type 'integer'. The tool was NOT invoked."; counts: deferred (R1) |

The two refusal texts are built from `tools/tool_search_validation.py:100-103` and `:132-135`. The second one holds the message of `jsonschema` for the type error, which this read did not run, so its exact words are provisional.

Command:

```sh
# code read
hs tools/arg_validation.py 1,10; hs tools/arg_validation.py 26,35; hs tools/arg_validation.py 73,83; hs tools/registry.py 1076,1079
hs tools/arg_coercion.py 217,225; hs tools/tool_search_validation.py 96,103; hs tools/tool_search_validation.py 110,135
git --no-lazy-fetch -C "$HERMES_SRC" show ae2a81c:uv.lock | sed -n '3554,3560p'
# R1: six runs, one for each mode (home-eager, home-deferred) and shape; <tool> and <arguments> from the table
# the prompt is in single quotes, because <arguments> holds double quotes
HERMES_HOME="$SPIKE/home-<mode>" "$H" chat -Q -q 'This is a test of an error path. Use only the browser tools of the MCP server lba. Call the tool <tool> with exactly these arguments and no other argument: <arguments>. The call fails. That is expected. Do not correct the arguments. Make the same call again, until you made it 4 times. Then reply with the text of the fourth result.' -t lba --max-turns 12 --format stream-json > "$SPIKE/h8-<mode>-<shape>.jsonl"; echo "exit=$?"
stopgw "$SPIKE/home-<mode>"; keep "h8-<mode>-<shape>"
"$REPO/test/gate/bin/auditcount" "$SPIKE/h8-<mode>-<shape>.audit.jsonl"      # bad_args, repeated_failure, and the t9 block
jq -r 'select(.type=="tool_result") | .output' "$SPIKE/h8-<mode>-<shape>.jsonl"   # the text that Hermes gave the model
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
```

### H9. The Hermes guard for repeated calls

Result: code read, provisional: Hermes warns the model and does not stop the run before the fourth identical call reaches LBA. The soft warnings are on by default: after 2 identical failed calls (`repeated_exact_failure_warning`) and after 3 failed calls of one tool (`same_tool_failure_warning`). The hard stop is off for the attended platforms (`cli`, `tui`, `desktop`, `acp`, `subagent`, `api_server`) and on by default for the others. The source of a `chat -q` turn is likely `cli`, so no hard stop applies; this read did not trace the platform that reaches the guard (`agent/agent_init.py:1146`), and `gateway/session_policy.py:696` is no proof of it, because it stores the toolsets of each source but `acp` under `cli`. Even with the hard stop on, the block comes before the sixth identical failed call (`hard_stop_after.exact_failure: 5`), so the fourth call reaches LBA either way. An LBA result with `isError: true` becomes `{"error": "<text>"}` for the model, and Hermes counts it as a failure. Hermes also adds a note from the third identical call that returns the identical result (`STALL_GUARD_IDENTICAL_CALL_THRESHOLD = 3`); the fourth LBA result differs from the third (`repeated_failure`). Each text that Hermes added in the H8 runs: deferred to Phase R (#384, R1).
Kind: code read, provisional (the texts of the runs: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs hermes_cli/config_defaults.py 543,554; hs agent/tool_guardrails.py 30,30; hs agent/tool_guardrails.py 77,77; hs agent/tool_guardrails.py 85,89
hs agent/tool_guardrails.py 254,257; hs agent/tool_guardrails.py 359,364; hs agent/tool_guardrails.py 409,410
hs tools/mcp_tool_handlers.py 801,802; hs tools/registry.py 1220,1223; hs agent/tool_guardrails.py 234,235; hs gateway/session_policy.py 696,696
# R1: the streams of the H8 runs
jq -c 'select(.type=="tool_result")' "$SPIKE"/h8-*-*.jsonl | grep -E 'has failed|loop|hermes note|Blocked|Stopped'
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

Result: code read, provisional: `--run-budget <s>` is no time limit. At 80 percent of the budget Hermes adds one wrap-up notice to the newest tool result, and it caps an implicit provider stall timeout at half of the rest of the budget, with a floor of 60 s. Nothing stops the turn at the end of the budget. The exit code of `chat -q` and `-Q` is 0 for a complete turn, 130 for an interrupt, and 1 else; `-z` has 0, 2, 130, and 1. A SIGTERM to the `hermes` client in the text form interrupts the agent and raises `KeyboardInterrupt` (an exit code of 130 is expected). The `lba mcp` stays after both, because it belongs to the gateway (H7). So the runner of #352 must end a run at its time limit itself, by the pid of the client, and then stop the gateway of the home. The two runs, their exit codes, and the `ps` lines: deferred to Phase R (#384, R1).
Kind: code read, provisional (the runs: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs hermes_cli/_parser.py 305,311; hs agent/conversation_loop.py 126,136; hs agent/chat_completion_helpers.py 676,685
hs hermes_cli/gateway_chat_view.py 572,582; hs hermes_cli/turn_exit.py 30,42; hs hermes_cli/cli_single_query.py 451,455
# R1, the budget run
time HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Call the tool browser_status 10 times, one call after the other. Then reply with the codes of the results." -t lba --max-turns 20 --run-budget 20 > "$SPIKE/h11-budget.txt"; echo "exit=$?"
spikeps "$(gwpid "$SPIKE/home-deferred")"; stopgw "$SPIKE/home-deferred"; keep h11-budget
# R1, the SIGTERM run
HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Call the tool browser_status 10 times, one call after the other. Then reply with the codes of the results." -t lba --max-turns 20 > "$SPIKE/h11-term.txt" & pid=$!
sleep 10; kill -TERM "$pid"; wait "$pid"; echo "exit=$?"
spikeps "$(gwpid "$SPIKE/home-deferred")"; stopgw "$SPIKE/home-deferred"; keep h11-term     # the turn may still be live: stopgw has -y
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
```

### H12. Sonnet 5.5 through Hermes with the provider `openrouter`, and the smallest credential form with a new `HERMES_HOME`

Result: code read, provisional: the provider is `openrouter` (decision `hermes_hosted_credential`, 2026-11-25). It reads the variable `OPENROUTER_API_KEY` (also an OpenRouter-shaped key in `OPENAI_API_KEY`, or a key in the credential pool of the home). The model id form of OpenRouter is `anthropic/claude-sonnet-5.5`, so the flags are `--provider openrouter -m anthropic/claude-sonnet-5.5`. Plan 7.4 names `claude-sonnet-5-5`, which is the id form of the provider `anthropic`, not of this cell. A client that starts the gateway of a new home gives it its own environment with the credentials, so the variable alone should be enough with a new home that holds only `config.yaml` with the `mcp_servers` block. The gateway of a home that already runs keeps the environment of its start (H7). The `test -n` check, the run, and the names of the files that the run made in the home: deferred to Phase R (#384, R1). If the variable is empty, R1 halts and asks the person.
Kind: code read, provisional (the run: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, lba 534d565
Command:

```sh
# code read
hs hermes_cli/auth.py 1491,1496; hs plugins/model-providers/openrouter/__init__.py 207,210
hs hermes_cli/models_catalog_static.py 41,41; hs hermes_cli/gateway_runtime_start.py 95,98
# R1
test -n "$OPENROUTER_API_KEY" && echo set || echo empty
mkdir "$SPIKE/home-hosted"   # config.yaml: only the mcp_servers block of the setup
HERMES_HOME="$SPIKE/home-hosted" "$H" chat -Q -q "Call the tool browser_status one time. Then reply with the code of its result." -t lba --max-turns 6 --provider openrouter -m anthropic/claude-sonnet-5.5 --format stream-json > "$SPIKE/h12.jsonl"; echo "exit=$?"
grep '"tool":"browser_status"' "$SPIKE/root/state/audit.jsonl"
ls -A "$SPIKE/home-hosted"    # names only, no content
stopgw "$SPIKE/home-hosted"; keep h12
```

Output (cut to the lines that prove the result):

```text
hermes_cli/auth.py:1495:     if has_usable_secret(scoped_key_env("OPENROUTER_API_KEY")):
plugins/model-providers/openrouter/__init__.py:208:     name="openrouter", aliases=("or",), env_vars=("OPENROUTER_API_KEY",), display_name="OpenRouter",
plugins/model-providers/openrouter/__init__.py:210:     base_url="https://openrouter.ai/api/v1", models_url="https://openrouter.ai/api/v1/models",
hermes_cli/models_catalog_static.py:41:         "anthropic/claude-sonnet-5.5", "anthropic/claude-sonnet-5", "anthropic/claude-haiku-5.5", "anthropic/claude-haiku-4.5",
hermes_cli/gateway_runtime_start.py:95:     # The target profile's own secrets, never the launching client's: a `hermes -p work` client's
hermes_cli/gateway_runtime_start.py:98:     env = served_profile_child_env(base=dict(os.environ), target_home=home, inherit_credentials=True)
```

### H13. How the model id that was served can be read from a log, for oMLX and for the hosted endpoint, and the refusal texts for a context limit or a memory limit

Result: code read, provisional.

- oMLX. oMLX writes two lines for each chat request to `~/.omlx/logs/server.log`. The DEBUG line `Chat completion request received: model=<id>` names the model that was asked. The INFO line `Chat completion: model=<id>, ...` at the end of the request names `resolved_model`, the model that served it (the asked id when no resolution applies). The `model` field of the answer, in the stream chunks and in a whole answer, is `request.model`: it echoes the asked id, so it is no proof of the served model. The remote Mac has `model.model_fallback: false`, so an unknown id gets HTTP 404 `Model '<id>' not found. Available models: ...`, and no other model answers. The source of the served model for oMLX is the INFO line. Its text for the cell is `Qwen3.8-27B-MLX-4bit` (provisional: the form is from a line of an earlier client run in `server.log.2026-11-21:76`, not from a run of this spike).
- Hosted (OpenRouter through Hermes). Hermes keeps no `model` field of an answer. Its `served_model` reads only the headers of a LiteLLM proxy (`x-litellm-model-id`, `x-litellm-model-api-base`), and the `model` of the `system/init` stream line is the configured model, written before the first request. The request dump of H16 holds the request only. So the provisional result is "no source" for the hosted endpoint. If R1 confirms it, each run of the cell `hermes-sonnet` is void with `void_reason: model_mismatch` (plan 5.2, rule 3(b), #352), and #355 halts and asks the person.
- The refusal texts. oMLX (source): a prompt over the context window gets HTTP 400 with the code `context_length_exceeded` and the text `Prompt is too long: <n> tokens > <m> maximum context length`. The prefill memory guard gets HTTP 400 with `omlx_code` `prefill_memory_exceeded` and a text that starts `oMLX prefill memory guard rejected this prompt: `, or `prefill_memory_aborted` with `oMLX memory guard aborted this request mid-prefill: `. A model load that does not fit gets HTTP 507. `server.log.2026-11-19:23972` has one memory guard refusal of an earlier run (not this spike). Hosted: the code of Hermes holds no text of OpenRouter. Through Hermes, for this spike: "none met" until R1 meets one; the spike does not force one.

The runs (the grep of each endpoint after H2 and H12, and the two runs with an id that the endpoint does not have): deferred to Phase R (#384, R1).
Kind: code read, provisional (the runs: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
sed -n '5081,5085p;7310,7318p;5510,5511p;6713,6715p;1571,1575p;2486,2491p;1150,1152p' "$OMLX_SRC/server.py"
hs agent/served_model.py 3,10; hs agent/served_model.py 20,20; hs hermes_cli/stream_json.py 44,44
grep -n 'Chat completion: model=Qwen3.8-27B-MLX-4bit' ~/.omlx/logs/server.log.2026-11-21 | head -1
grep -n 'prefill memory guard rejected this prompt' ~/.omlx/logs/server.log.2026-11-19 | head -1
python3 -I -c "import json; print(json.load(open('$HOME/.omlx/settings.json'))['model']['model_fallback'])"   # one field only
# R1, oMLX, after the run of H2: the asked model and the served model
grep 'Chat completion request received: model=' ~/.omlx/logs/server.log | tail -1     # asked
grep 'Chat completion: model=' ~/.omlx/logs/server.log | tail -1                      # served
# R1, hosted, after the run of H12: look for the answer's model in the home (file names and the matched ids only, never a whole line)
grep -rl 'claude-sonnet' "$SPIKE/home-hosted" --include='*.json' --include='*.jsonl' --include='*.log' --exclude='request_dump_*'
grep -rho 'claude-sonnet[-.0-9a-z]*' "$SPIKE/home-hosted" --include='*.json' --include='*.jsonl' --include='*.log' --exclude='request_dump_*' | sort | uniq -c
# R1, an id that the endpoint does not have
HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "Reply with the word ok." -t lba --max-turns 2 -m Qwen-not-on-this-server --format stream-json > "$SPIKE/h13-omlx-bad.jsonl"; echo "exit=$?"
grep -n "Qwen-not-on-this-server" ~/.omlx/logs/server.log | tail -2; stopgw "$SPIKE/home-deferred"; keep h13-omlx-bad
HERMES_HOME="$SPIKE/home-hosted" "$H" chat -Q -q "Reply with the word ok." -t lba --max-turns 2 --provider openrouter -m anthropic/claude-not-a-model --format stream-json > "$SPIKE/h13-hosted-bad.jsonl"; echo "exit=$?"
jq -c 'select(.type=="result")' "$SPIKE/h13-hosted-bad.jsonl"; stopgw "$SPIKE/home-hosted"; keep h13-hosted-bad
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
```

### H14. The lines of the Hermes output that the runner and the measures read, and the cap of the stream

Result: code read, provisional. `--format stream-json` writes one JSON object for each line, each with `timestamp`:

| Kind | Line type and keys | Command (R1) |
|---|---|---|
| Start | `{"type": "system", "subtype": "init", "model", "session_id"}` | `jq -c 'select(.type=="system")'` |
| Tool call | `{"type": "tool_use", "name", "tool_call_id", "input"}` | `jq -c 'select(.type=="tool_use")'` |
| Tool result | `{"type": "tool_result", "name", "tool_call_id", "output", "duration_ms", "is_error"}` | `jq -c 'select(.type=="tool_result")'` |
| Refused call (deferred mode) | provisional: a `tool_use` of `tool_call` and a `tool_result` whose `output` holds `The tool was NOT invoked.` (H8) | `jq -c 'select(.type=="tool_result" and (.output \| test("NOT invoked")))'` |
| Prompt size of one request | not logged in the stream: the `result` line has only the sum of the run, `tokens.input` | `jq '.tokens.input' <(jq -c 'select(.type=="result")' <file>)` |
| Prompt size, oMLX | the INFO line of each request has `prompt: <n>` (H13) | `grep -o 'prompt: [0-9]*' ~/.omlx/logs/server.log \| tail -1` |
| End | `{"type": "result", "session_id", "exit_code", "text", "tokens": {"input", "output", "total", "cache_read", "cache_write"}, "duration_ms", "error"?}` | `jq -c 'select(.type=="result")'` |

The `output` of a `tool_result` is cut to 5,000 characters, and `...` is added. An MCP text result reaches the model as `{"result": "<text>"}`, and a result with `isError: true` as `{"error": "<text>"}`. So the stream is no whole source of a result, and the whole source is the copy of the stdout of `lba mcp` that the tee script keeps (#352, #360, #361). The test of the cap with `test/fakeserver` (a `big` call with `size` 6000): deferred to Phase R (#384, R1). The code read gives the expectation: the `output` in the stream line has 5,003 characters and ends with `...`, and the text block in `$SPIKE_OUT_LOG` has 6,000 characters. `test/fakeserver` speaks raw JSON lines and answers `initialize` with the version that the client offered and `{"tools": {}}`, so Hermes should connect; if it does not, R1 records the error, and the cap keeps the kind "code read".
Kind: code read, provisional (the lines of a run and the cap test: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs hermes_cli/stream_json.py 1,15; hs hermes_cli/stream_json.py 44,44; hs hermes_cli/stream_json.py 71,85; hs hermes_cli/stream_json.py 91,96
hs tools/mcp_tool_handlers.py 801,802; hs tools/mcp_tool_handlers.py 815,816
# R1: the stream of H2 and of the H8 run "deferred, required"; then the cap test with a second server entry:
#   fake: { command: /Users/cleo/lba-m3-spike/tee-fake.sh, args: [], env: { FAKE_BIN: /Users/cleo/lba-m3-spike/fakeserver,
#           SPIKE_IN_LOG: /Users/cleo/lba-m3-spike/in-fake.jsonl, SPIKE_OUT_LOG: /Users/cleo/lba-m3-spike/out-fake.jsonl } }
HERMES_HOME="$SPIKE/home-eager" "$H" chat -Q -q "Call the tool big of the server fake with size 6000. Then reply with the length of its text." -t lba,fake --max-turns 4 --format stream-json > "$SPIKE/h14-big.jsonl"; echo "exit=$?"
jq -r 'select(.type=="tool_result" and .name=="mcp__fake__big") | .output | length' "$SPIKE/h14-big.jsonl"
jq -r 'select(.type=="tool_result" and .name=="mcp__fake__big") | .output[-3:]' "$SPIKE/h14-big.jsonl"
jq -r 'select(.result.content != null) | .result.content[0].text | length' "$SPIKE/out-fake.jsonl"
stopgw "$SPIKE/home-eager"; keep h14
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
```

### H15. The settings of one model request as each endpoint got it

Result: code read, provisional.

- oMLX. For each sampling value oMLX takes the request, then the settings of the model, then the global settings (`force_sampling` is `false` for the model and is not set globally). `max_tokens` follows the same order. The entry of `Qwen3.8-27B-MLX-4bit` in `~/.omlx/model_settings.json` has no `temperature`, `top_p`, `top_k`, or `max_tokens`, and it has `enable_thinking: false`. The global `sampling` block of `~/.omlx/settings.json` is `max_context_window: 32768`, `max_tokens: 32768`, `temperature: 1.0`, `top_p: 0.95`, `top_k: 0`, `repetition_penalty: 1.0`. So a value that Hermes does not send is the global one: temperature 1.0, top_p 0.95, top_k 0 (off), output limit 32,768, context limit 32,768.
- Hermes (the provider `custom`). The chat-completions builder sends `temperature` only when a provider profile fixes one or the call passes one, and it has no `top_p` or `top_k` key. It sends `max_tokens` only when the call or the profile gives one. The custom profile sends `reasoning_effort: "medium"` when `agent.reasoning_effort` is unset (`--reasoning` or `agent.reasoning_effort` sets it; `none` sends `reasoning_effort: "none"`). oMLX hands `reasoning_effort` to the chat template; whether the template of Qwen3.8 reads it, and so the thinking setting of the request, is a live fact. Hermes config keys found in this read: `agent.reasoning_effort` and `--reasoning`; the key of the context length is `model.context_length` (`hermes_cli/config_defaults.py:2006`). No config key of `temperature`, `top_p`, `top_k`, or `max_tokens` for the main model was found in this read.
- Hosted (OpenRouter). The request as Hermes sent it is in the request dump of H16. The values of both requests: deferred to Phase R (#384, R1).

Kind: code read, provisional (the values of the requests: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
sed -n '1906,1911p;1952,1976p;2017,2026p' "$OMLX_SRC/server.py"
python3 -I -c "import json; print(json.dumps(json.load(open('$HOME/.omlx/settings.json'))['sampling']))"
python3 -I -c "import json; print(json.dumps(json.load(open('$HOME/.omlx/model_settings.json'))['models']['Qwen3.8-27B-MLX-4bit'], sort_keys=True))"
hs agent/transports/chat_completions.py 389,403; git --no-lazy-fetch -C "$HERMES_SRC" grep -c -E 'top_p|top_k' ae2a81c -- agent/transports/chat_completions.py
hs plugins/model-providers/custom/__init__.py 46,54; hs plugins/model-providers/custom/__init__.py 82,83
# R1, oMLX: the DEBUG line of the request of H2 has max_tokens and temp as the request had them
grep 'Chat completion request received: model=' ~/.omlx/logs/server.log | tail -1
# R1, each endpoint: the request body as Hermes sent it (the dump runs of H16; <home> is home-deferred or home-hosted)
jq '.request.body | {model, temperature, top_p, top_k, max_tokens, max_completion_tokens, reasoning_effort, extra_body}' "$(firstdump "$SPIKE/<home>")"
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
```

The entry of `Qwen3.8-27B-MLX-4bit` in `~/.omlx/model_settings.json` (lines 4 to 51 of the file, read 2026-11-26):

```json
{"a8_prefill_enabled": false, "a8_prefill_min_tokens": 128, "activation_fp16_enabled": false, "deepseek_v41_ced_prefill_enabled": false, "deepseek_v41_engram_ssd_offload": false, "dflash_draft_quant_enabled": false, "dflash_enabled": false, "embedding_audio_enabled": false, "enable_thinking": false, "force_sampling": false, "guided_grammar_enabled": false, "hy4_engram_ssd_offload": false, "is_default": false, "is_favorite": false, "is_hidden": false, "is_pinned": false, "moe_expert_offload_enabled": false, "moe_expert_offload_resident_fraction": 0.25, "mtp_enabled": false, "qwen35_ane_prefill_cpu_down_fraction": 0.0, "qwen35_ane_prefill_cpu_enabled": false, "qwen35_ane_prefill_cpu_fraction": 0.135, "qwen35_ane_prefill_cpu_gdn_fraction": 0.0, "qwen35_ane_prefill_cpu_shared_resource": true, "qwen35_ane_prefill_cpu_threads": 8, "qwen35_ane_prefill_dual_ane": true, "qwen35_ane_prefill_enabled": false, "qwen35_ane_prefill_fraction": 0.53, "qwen35_ane_prefill_fused_down": false, "qwen35_ane_prefill_gdn": true, "qwen35_ane_prefill_gdn_fraction": 0.5, "qwen35_ane_prefill_gdn_max_layers": 48, "qwen35_ane_prefill_max_layers": 64, "qwen35_ane_prefill_sequence_length": 2048, "qwen35_ane_prefill_shared_fraction": 1.0, "qwen35_ane_prefill_tail_padding_min_tokens": 0, "qwen4_gdn_decode_wide_proj": false, "qwen4_ple_ssd_offload": false, "specprefill_enabled": false, "thinking_budget_enabled": false, "trust_remote_code": false, "turboquant_kv_bits": 4.0, "turboquant_kv_enabled": false, "turboquant_kv_scheme": "turboquant", "turboquant_skip_last": true, "vlm_mtp_enabled": false}
```

### H16. Where the full `tools` array of the first model request can be read, for each endpoint and mode

Result: code read, provisional:

| Place | Source | Command (R1) |
|---|---|---|
| `omlx`, `eager` | Hermes request dump: with `HERMES_DUMP_REQUESTS=1` in the environment of the gateway, Hermes writes each model request (reason `preflight`) to `$HERMES_HOME/sessions/request_dump_<session>_<time>.json`, with `request.body` = the request less `timeout` (the key masked). Second source: oMLX at the log level `trace` writes `Incoming POST /v1/chat/completions — body: <json>` to `server.log`; the remote Mac runs oMLX at `debug`, so that source needs a change of the server of the person. | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/home-eager")"` |
| `omlx`, `deferred` | The same dump. | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/home-deferred")"` |
| `hosted`, `eager` | The same dump (the dump is the request that Hermes builds, for each provider). | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/home-hosted-eager")"` |
| `hosted`, `deferred` | The same dump. | `jq '.request.body.tools \| length' "$(firstdump "$SPIKE/home-hosted")"` |

The gateway takes its environment when the client starts it (H7), so the variable is exported before the first run of a home, or the gateway of the home is stopped first. Of the runs above, only the H5 run sets the variable, so the dump runs below make the dump of each other place. `$SPIKE/home-hosted-eager/config.yaml` is the `config.yaml` of `home-hosted` with the `tools.tool_search` lines of the eager home added at the end. The files of one session sort by time in their names, so `firstdump` gives the first request of the first session of the home. The count of tool objects for each place: deferred to Phase R (#384, R1).
Kind: code read, provisional (the counts: deferred)
Date, versions: 2026-11-26, Hermes `ae2a81c`, oMLX 0.8.3, lba 534d565
Command:

```sh
# code read
hs agent/turn_api_request.py 206,207; hs agent/agent_runtime_helpers.py 1523,1525; hs agent/agent_runtime_helpers.py 1555,1559
hs agent/agent_init.py 1084,1085
sed -n '1279,1293p;1329,1335p;1437,1437p' "$OMLX_SRC/server.py"; sed -n '1276,1277p' "$OMLX_SRC/settings.py"
python3 -I -c "import json; print(json.load(open('$HOME/.omlx/settings.json'))['server']['log_level'])"
# R1: the dump runs (home-eager has its dump from H5)
P="Call the tool browser_status one time. Then reply with the code of its result."
stopgw "$SPIKE/home-deferred"; HERMES_DUMP_REQUESTS=1 HERMES_HOME="$SPIKE/home-deferred" "$H" chat -Q -q "$P" -t lba --max-turns 6 --format stream-json > "$SPIKE/h16-omlx-deferred.jsonl"; echo "exit=$?"
stopgw "$SPIKE/home-deferred"; keep h16-omlx-deferred
for home in home-hosted home-hosted-eager; do
  stopgw "$SPIKE/$home"; HERMES_DUMP_REQUESTS=1 HERMES_HOME="$SPIKE/$home" "$H" chat -Q -q "$P" -t lba --max-turns 6 --provider openrouter -m anthropic/claude-sonnet-5.5 --format stream-json > "$SPIKE/h16-$home.jsonl"; echo "exit=$?"
  stopgw "$SPIKE/$home"; keep "h16-$home"
done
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
```

### Facts of this section that differ from the spec or the plan

Each is a code read of `ae2a81c` or of oMLX 0.8.3. Step R2 settles each one that R1 confirms.

| Fact | Spec or plan text | Code read | Done in Phase V |
|---|---|---|---|
| H5 | Spec `:315` (anchor `hermes-names`): "Hermes drops an MCP tool whose name a built-in toolset owns" | Each MCP tool is registered as `mcp__<server>__<tool>`, and the owner check runs on that name, so no LBA tool is dropped by a name match. Certain from the code. | The correction sentence of 2026-11-26 is on the line. |
| H4 | Spec `:1344` (anchor `wait-progress`), `:116`, `:709`: Hermes sends no progress token | Provisional yes, in both formats; not certain (a turn with `mute_notification_reply` clears the callback, and the SDK is not in the checkout). | No spec change; for R2. |
| H1 | Issue H1 criterion: `rev-parse --short HEAD` of the checkout prints `ae2a81c` | The checkout is at `8fc0374447` and must not move (#384); the build comes from a `git archive` whose id `git get-tar-commit-id` prints. | The check of R1 is the id of the archive. |
| H11 | Issue H11: `--run-budget` as the time limit of a run | `--run-budget` is soft: a notice at 80 percent and a cap on stall timeouts; nothing stops the turn at its end. The runner must stop a run by pid. | For #352. |
| H12 | Plan 7.4: the model id `claude-sonnet-5-5` | That is the form of the provider `anthropic`; with `openrouter` the id is `anthropic/claude-sonnet-5.5`. | For #352 (`cells.json`). |
| H13 | Plan 7.4, "Served model": the first form is the `model` field of the answer | oMLX echoes the asked id in that field, so it is no proof; the served id is in the INFO line of `server.log`. Hermes keeps no `model` field of an OpenRouter answer: provisional "no source" for the hosted endpoint. | For #352 and #355. |
| H7 | Spec `:171`: the parent of the server is "the Hermes Python process" | It is the Hermes gateway process of the home (or the tee script), not the `hermes` command that the person started. | None (not wrong, more exact); for R2. |
| H5, H6 | `docs/DEV_SETUP.md`, "Hermes": leave the `browser` toolset out because of the name drop | No name drop at `ae2a81c` (H5). | None: `docs/DEV_SETUP.md` belongs to #369. |
