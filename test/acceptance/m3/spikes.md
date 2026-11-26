# M3 spikes

The record of the two client spikes of M3 (plan A1 and A2, `docs/M3_PROJECT_PLAN.md`): the facts of Hermes (#348, H1 to H16, in the section `## Hermes` that #348 puts before `## Claude Code`) and of Claude Code (#349, K1 to K16) that the runner (#352) and the tool list measure (#353) use. Each fact has one block: the fact, the result, the kind, the date with the versions, the command, and the output lines that prove the result. A credential is written as its variable name, never as a value. No command in this file stops a program by name (`test/gate/static_test.go` scans it): a process is stopped only by its pid.

## Claude Code

### Phase V (the tart VM), ruling R28

By the ruling of the person of 2026-11-26 (R28, #384, epic #371), this section was written in the tart VM, which cannot reach oMLX and runs no client with a model (plan D13). Each fact that a doc read, a code read, or a VM run that sends no model request can give is filled, with a kind that ends in "provisional". Each part that needs a model, oMLX, or the remote Mac has `Result: deferred to Phase R (#384, R1)` and the exact command that step R1 runs on the remote Mac. Step R1 replaces each provisional value with the live value, and step R2 fixes each reader that a different value breaks.

The kinds of this section:

- `vendor documents, provisional`: a page of the vendor documents, with its URL, read on 2026-11-26.
- `code read, provisional`: a read of the oMLX 0.8.3 source in the venv of the remote Mac (read only, through the share `/Volumes/My Shared Files/cleo` of the VM, which is `/Users/cleo` of the remote Mac), of the LBA tree, or of the Go SDK.
- `VM, no model, provisional`: a `claude` run in the VM that cannot send a request (see "The no-request guard" below).
- `live, deferred to Phase R (#384, R1)`: a fact that Phase V cannot give in any part; step R1 writes its kind.

### Versions and machine

- Claude Code 2.1.332 in the VM and on the remote Mac (the issue names 2.1.331). The two binaries are the same file: `shasum -a 256` gives `5b8214f8f082f3187420b27b4063b9b4f4d9412cd66ea436d6d1966ad582700f` for `/Users/admin/.local/share/claude/versions/2.1.332` (VM) and for `/Users/cleo/.local/share/claude/versions/2.1.332` (remote Mac, through the share). So a VM fact of the binary holds on the remote Mac. A fact of the account, the keychain, or the network does not.
- oMLX 0.8.3 (`omlx/_version.py`; the issue names 0.8.0), read in `/Users/cleo/.local/share/omlx/venv/lib/python3.12/site-packages/omlx/`. Paths below are relative to that `omlx/` folder.
- lba: the tagged build of `make gate-lba` at 534d565 (the tip of `project/13`), `test/gate/bin/lba`.
- Date: 2026-11-26. The VM runs were from 13:07Z to 13:21Z.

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

A fact of p1 to p10 is a fact of the client before its first model request: the start, the MCP link, the tool list, the request body, the signal handling. A fact that needs an answer of a model (a tool call, a tool result, a denial, the served model, the token counts) is deferred.

### The base command of R1 (remote Mac)

The base command of the issue, with one change: `< /dev/null`. Without it, a `-p` run that has no stdin from a pipe waits 3 s and warns on stderr: `Warning: no stdin data received in 3s, proceeding without it. If piping from a slow command, redirect stdin explicitly: < /dev/null to skip, or wait longer.` (p1, before `< /dev/null` was added). 2.1.332 takes each flag of the command: `claude --help` lists `--mcp-config`, `--strict-mcp-config`, `--allowedTools`, `--tools`, `--no-chrome`, `--model`, `--output-format`, `--verbose`, and `--no-session-persistence`, and p1 ran with all of them.

```sh
SPIKE=/Users/cleo/lba-m3-spike
cd $SPIKE && claude -p "<prompt>" \
  --mcp-config $SPIKE/lba.mcp.json --strict-mcp-config \
  --allowedTools "mcp__lba__*" --tools "" --no-chrome \
  --model claude-sonnet-5-5 \
  --output-format stream-json --verbose --no-session-persistence \
  < /dev/null > $SPIKE/<run>.jsonl; echo exit=$?
```

`$SPIKE/lba.mcp.json` is the config of the issue. Each run of R1 adds to the same `$SPIKE/root-cc` and to the same two tee logs (`tee -a`), so a fact that counts lines of one run (K4) first runs `rm -rf $SPIKE/root-cc` and empties the two tee logs, as each Phase V run did. A fact that reads the files "after the K2 run" reads them before the next run. The K2 prompt is "Call the tool browser_status of the server lba one time. Then reply with the code of its result."

### K1. The version of Claude Code, and where the credential of the hosted model comes from.
Result: provisional. The version is 2.1.332 in the VM and on the remote Mac (one file, same sha256). `apiKeySource` is a key of the first stream line (`system`/`init`). With a new, empty home it is `"none"` and the run is not logged in (p1); with `ANTHROPIC_API_KEY` in the environment it is `"ANTHROPIC_API_KEY"` (p3); with only `ANTHROPIC_AUTH_TOKEN` it is `"none"` and the run still builds a request (p5). The settings of the remote Mac name the model `opus`, not `fable` as the issue says, so each run passes `--model`. The source of the credential on the remote Mac (the login of `~/.claude`, see K14) is deferred to Phase R (#384, R1).
Kind: VM, no model, provisional; code read, provisional (the settings file).
Date, versions: 2026-11-26, Claude Code 2.1.332, lba 534d565.
Command:
```sh
claude --version
shasum -a 256 /Users/admin/.local/share/claude/versions/2.1.332 "/Volumes/My Shared Files/cleo/.local/share/claude/versions/2.1.332"
head -1 $VSPIKE/p1.jsonl | jq -c '{apiKeySource, model, claude_code_version}'   # and p3, p5
python3 -c "import json; print(json.load(open('/Volumes/My Shared Files/cleo/.claude/settings.json'))['model'])"
# R1, remote Mac, after the K2 run:
claude --version; head -1 $SPIKE/k2.jsonl | jq -c '{apiKeySource, model, claude_code_version}'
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
```

### K2. The headless run with LBA as the only MCP server and one tool call, and the tools that the model gets.
Result: provisional for the tool list; the call is deferred to Phase R (#384, R1). The first stream line lists exactly the 13 LBA tools as `mcp__lba__<tool>` and the server `lba` as `connected`. It lists no `Bash`, no `WebFetch`, no `ToolSearch`, and no `mcp__claude-in-chrome__` tool (p1). `lba mcp` answered `tools/list` with the same 13 names (the tee log). The first request body of p3 has the 13 LBA tools with their full schemas and one more entry, `DeferredToolPlaceholder` with `defer_loading` (K10). The audit line pair of `browser_status` with the code `no_browser` needs a model that calls the tool: R1. The audit file of p1 is empty, as no tool was called.
Kind: VM, no model, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332, lba 534d565.
Command:
```sh
head -1 $VSPIKE/p1.jsonl | jq -c '{tools, mcp_servers}'
jq -c 'select(.result.tools) | [.result.tools[].name]' $VSPIKE/cc-out.jsonl
wc -c < $VROOT/root-cc/state/audit.jsonl
# R1, remote Mac: the base command with the K2 prompt, > $SPIKE/k2.jsonl, then
grep '"tool":"browser_status"' $SPIKE/root-cc/state/audit.jsonl
head -1 $SPIKE/k2.jsonl | jq -c '{tools, mcp_servers}'
```
Output (cut to the lines that prove the result):
```
{"tools":["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","mcp__lba__wait_for"],"mcp_servers":[{"name":"lba","status":"connected","source":"dynamic"}]}
["act","browser_launch","browser_status","find","hand_over","navigate","page_text","read_page","tab_add","tab_close","tab_list","tab_open","wait_for"]
0
```

### K3. The allowed tools pattern for the whole server: `mcp__lba__*` or `mcp__lba`.
Result: deferred to Phase R (#384, R1) for the `permission_denials` of the three runs. The vendor documents say that both forms allow each tool of the server: "`mcp__puppeteer` matches any tool provided by the `puppeteer` server" and "`mcp__puppeteer__*` uses wildcard syntax and also matches all tools from the `puppeteer` server" (https://code.claude.com/docs/en/permissions, read 2026-11-26). The wildcard form is the safe one: "A `<server>` that contains `__` or ends in `_`: write the wildcard form". `lba` has neither, so both forms are expected to give no denial. The `result` line has the key `permission_denials` (`[]` in p1).
Kind: vendor documents, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332.
Command:
```sh
tail -1 $VSPIKE/p1.jsonl | jq -c '{permission_denials}'
# R1, remote Mac: the base command with the K2 prompt, three times:
#   --allowedTools "mcp__lba__*"  > $SPIKE/k3-star.jsonl
#   --allowedTools "mcp__lba"     > $SPIKE/k3-server.jsonl
#   no --allowedTools             > $SPIKE/k3-none.jsonl
for f in k3-star k3-server k3-none; do echo "$f $(tail -1 $SPIKE/$f.jsonl | jq -c .permission_denials)"; done
```
Output (cut to the lines that prove the result):
```
{"permission_denials":[]}   (p1, VM: no tool call in that run)
```

### K4. Does 2.1.332 take `--max-turns`?
Result: provisional for the flag; the run part is deferred to Phase R (#384, R1). `claude --help` has no `--max-turns` (count 0), as the lens says, and the CLI reference says "`claude --help` does not list every flag". The parser takes the flag: p8 with `--max-turns 1` ran to its `result` line, while an unknown flag ends the run at once with `Error: unknown option`. The vendor documents: "`--max-turns` | Limit the number of agentic turns (print mode only). No limit by default." (https://code.claude.com/docs/en/cli-reference, read 2026-11-26). Whether a run with `--max-turns 1` stops after one turn needs a model.
Kind: VM, no model, provisional; vendor documents, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332.
Command:
```sh
claude --help | grep -c -- --max-turns
# p8: the no-request form with --max-turns 1; then the same form with --no-such-flag-k4
tail -1 $VSPIKE/p8.jsonl | jq -c '{type, subtype, num_turns, result}'
# R1, remote Mac: rm -rf $SPIKE/root-cc and empty the two tee logs, then the base command with --max-turns 1 and the prompt
# "Call the tool browser_status of the server lba two times, one call after the other. Then reply with the code of the last result."
#   > $SPIKE/k4.jsonl; echo exit=$?
tail -1 $SPIKE/k4.jsonl | jq -c '{subtype, num_turns, terminal_reason, is_error}'
jq -c 'select(.event=="start" and .tool=="browser_status")' $SPIKE/root-cc/state/audit.jsonl | wc -l   # an audit line has "event", not "phase" (internal/audit/audit.go)
```
Output (cut to the lines that prove the result):
```
0
p8: {"type":"result","subtype":"success","num_turns":1,"result":"Not logged in · Please run /login"}
--no-such-flag-k4: Error: unknown option '--no-such-flag-k4'   exit=1
```

### K5. The output format that counts turns and tokens.
Result: provisional for the key names; deferred to Phase R (#384, R1) for the lines of a tool call, a tool result, and a refused call. The last line has `"type":"result"`. Its keys (p1): `api_error_status`, `duration_api_ms`, `duration_ms`, `fast_mode_disabled_reason`, `fast_mode_state`, `is_error`, `modelUsage`, `model_usage_since_last_result`, `num_turns`, `permission_denials`, `queued_turn_count`, `result`, `result_index`, `safety_stops`, `session_id`, `stop_reason`, `subagent_stats`, `subtype`, `terminal_reason`, `total_cost_usd`, `type`, `usage`, `uuid`. The turns: `num_turns`. The tokens: `usage.input_tokens`, `usage.output_tokens`, `usage.cache_creation_input_tokens`, `usage.cache_read_input_tokens`, and `modelUsage` by model. The time: `duration_ms`, and `duration_api_ms` for the model part. An `assistant` line has `message.usage.input_tokens`, the input tokens of one model request (p1 has the key, with 0). A failed request that the client retries gives a line `{"type":"system","subtype":"api_retry"}` with `attempt`, `max_retries`, `retry_delay_ms`, `error_status`, `error` (p7), and a run that ends on an API error has `terminal_reason` `"api_error"` and `is_error` `true` (p1, p3). From general knowledge, not seen here: a tool call is a `content` item `{"type":"tool_use"}` of an `assistant` line, and a tool result is a `content` item `{"type":"tool_result"}` of a `user` line, with the text in its `content`.
Kind: VM, no model, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332.
Command:
```sh
tail -1 $VSPIKE/p1.jsonl | jq -c 'keys'
sed -n 2p $VSPIKE/p1.jsonl | jq -c '.message.usage | keys'
sed -n 2p $VSPIKE/p7.jsonl | jq -c 'del(.session_id, .uuid)'
# R1, remote Mac, from k2.jsonl and from a K9 run that the client refused:
jq -c 'select(.type=="assistant") | .message.content[] | select(.type=="tool_use")' $SPIKE/k2.jsonl | head -1
jq -c 'select(.type=="user") | .message.content[] | select(.type=="tool_result")' $SPIKE/k2.jsonl | head -1
jq -c 'select(.type=="assistant") | .message.usage.input_tokens' $SPIKE/k2.jsonl
tail -1 $SPIKE/k2.jsonl | jq -c '{num_turns, duration_ms, duration_api_ms, usage, modelUsage}'
```
Output (cut to the lines that prove the result):
```
["api_error_status","duration_api_ms","duration_ms","fast_mode_disabled_reason","fast_mode_state","is_error","modelUsage","model_usage_since_last_result","num_turns","permission_denials","queued_turn_count","result","result_index","safety_stops","session_id","stop_reason","subagent_stats","subtype","terminal_reason","total_cost_usd","type","usage","uuid"]
["cache_creation","cache_creation_input_tokens","cache_read_input_tokens","fallback_credit","inference_geo","input_tokens","iterations","output_tokens","output_tokens_details","server_tool_use","service_tier","speed"]
{"type":"system","subtype":"api_retry","attempt":1,"max_retries":10,"retry_delay_ms":611,"error_status":null,"error":"unknown"}
```

### K6. The MCP time limits, and the move of a long call to the background.
Result: provisional from the vendor documents and the binary; the live try is deferred to Phase R (#384, R1). The values of record:

| Variable | Default | Meaning (vendor documents) |
|---|---|---|
| `MCP_TIMEOUT` | 30000 ms | "Timeout in milliseconds for MCP server startup (default: 30000, or 30 seconds)". The p1 debug log has `MCP server "lba": Starting connection with timeout of 30000ms`. |
| `MCP_TOOL_TIMEOUT` | 100000000 ms, about 28 hours | "Timeout in milliseconds for MCP tool execution (default: 100000000, about 28 hours). ... Stdio and WebSocket servers have no per-request timer. A per-server `timeout` field in `.mcp.json` overrides this for that server." |
| `CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT` | 1800000 ms for a stdio server (300000 for a network server) | "When a stdio, HTTP, SSE, WebSocket, or claude.ai connector MCP server sends no response and no progress notification for this long, the tool call aborts with an error instead of waiting for the overall `MCP_TOOL_TIMEOUT`. ... Set to `0` to disable the idle check. ... the value is capped at the effective `MCP_TOOL_TIMEOUT`. A per-server `timeout` in `.mcp.json` of at least 1000 raises that server's idle window to at least the `timeout` value." |
| `CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS` | 120000 ms | "Elapsed time in milliseconds before a still-running MCP tool call moves to a background task (default: 120000, or 2 minutes). Set to `0` to turn automatic backgrounding off." |

Source: https://code.claude.com/docs/en/env-vars, read 2026-11-26, and https://code.claude.com/docs/en/mcp ("Automatic backgrounding of long tool calls", "Time limits on MCP tool calls"), read 2026-11-26.

Two lens expectations differ from the documents:

- The background move does not happen in a `-p` run. The mcp page: "Some calls never move to the background: ... Calls in non-interactive mode, unless `CLAUDE_AUTO_BACKGROUND_TASKS` is set to `1`, since a one-shot run can end before the result arrives". The lens said that a call that runs past 120,000 ms moves to a background task and that a `-p` run does not wait for it.
- Claude Code reads the `timeout` key of a server entry. The mcp page: "Per server: add a `timeout` field in milliseconds to that server's configuration entry ... The per-server `timeout` is a hard wall-clock limit per tool call, and progress notifications from the server don't extend it. Values below 1000 are ignored and fall through to `MCP_TOOL_TIMEOUT`". The 2.1.332 binary has the same text as the help of the key: "Per-server tool-call timeout in milliseconds. Overrides the MCP_TOOL_TIMEOUT environment variable for this server. Hard wall-clock limit per call; progress notifications do not extend it." The two forms may not be the same for lba. The documents say that progress notifications do not extend the per-server `timeout`; for `MCP_TOOL_TIMEOUT` they do not say, and they say that a progress notification resets the idle check, which is capped at `MCP_TOOL_TIMEOUT`. lba sends progress every 5 s while a prompt is open, when the client gave a progress token (D9 of `docs/M2.2_PROJECT_PLAN.md`, K7). So for a call of lba that waits on a prompt, only the per-server `timeout` key is documented as a hard limit. The tool `slow` of `test/fakeserver` sends no progress, so the runs k6-env and k6-key below cannot show a difference. The form of `tool_timeout_s` for #352 waits for R1 and K7. R1 proves which form ends a silent call after about 10 s.

The two limits of the spec note (`BROWSER_AGENT_SPEC.md:116`, "The 28-hour number above and the 1800-second idle limit are not reconciled") are reconciled by these documents: 28 hours is the wall-clock limit of a call, and 1800 s is the idle limit of a stdio server, which a response or a progress notification resets. The message of the binary for the idle limit: "aborting: no response or progress notification for ...s (idle timeout ...s; aborting. If this server is configured in your MCP settings, set a per-server "timeout" (ms) to allow longer silent runs for just this server; otherwise set CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT (ms) globally (0 disables)". This record changes no spec line in Phase V: the correction of the spec note is a criterion of R1, and R2 writes it. The proposed sentence: "Correction of 2026-11-26 (M3 spike K6, Claude Code 2.1.332): the two limits are reconciled. `MCP_TOOL_TIMEOUT` (default 100,000,000 ms, about 28 hours) is the wall-clock limit of one call, and `CLAUDE_CODE_MCP_TOOL_IDLE_TIMEOUT` (default 1,800,000 ms for a stdio server) ends a call that sends no response and no progress notification for that long; a progress notification resets the idle limit and does not extend the wall-clock limit."

Claude Code connects to `test/fakeserver` (p10): it falls back to the `initialize` handshake, and the first stream line lists its seven tools. So the live try of R1 can use it.
Kind: vendor documents, provisional; code read, provisional (the binary); VM, no model, provisional (p1, p10).
Date, versions: 2026-11-26, Claude Code 2.1.332, lba 534d565.
Command:
```sh
grep 'Starting connection with timeout' $VSPIKE/p1-debug.log
head -1 $VSPIKE/p10.jsonl | jq -c '{tools, mcp_servers}'
grep 'MCP server "fake"' $VSPIKE/p10-debug.log | grep -o 'protocolEra":"[a-z]*'
# R1, remote Mac. Build the fake server, and write two configs:
#   go build -o $SPIKE/fakeserver ./test/fakeserver
#   $SPIKE/fake.mcp.json:         {"mcpServers": {"fake": {"command": "/Users/cleo/lba-m3-spike/fakeserver", "args": []}}}
#   $SPIKE/fake-timeout.mcp.json: {"mcpServers": {"fake": {"command": "/Users/cleo/lba-m3-spike/fakeserver", "args": [], "timeout": 10000}}}
# Each run: the base command with --mcp-config $SPIKE/<config> --allowedTools "mcp__fake__*", and `date +%s` before and after.
#   k6-default:  fake.mcp.json, prompt "Call the tool slow with ms 150000. Then reply with its text."
#   k6-bg0:      the same with CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0
#   k6-env:      MCP_TOOL_TIMEOUT=10000, fake.mcp.json, prompt with ms 20000
#   k6-key:      no variable, fake-timeout.mcp.json, prompt with ms 20000
for f in k6-default k6-bg0 k6-env k6-key; do echo "$f"; jq -c 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | {is_error, content}' $SPIKE/$f.jsonl; tail -1 $SPIKE/$f.jsonl | jq -c '{duration_ms, result}'; done
```
Output (cut to the lines that prove the result):
```
2026-11-26T13:20:59.478Z [DEBUG] MCP server "lba": Starting connection with timeout of 30000ms
{"tools":["mcp__fake__big","mcp__fake__die","mcp__fake__echo","mcp__fake__error","mcp__fake__garbage","mcp__fake__hold","mcp__fake__slow"],"mcp_servers":[{"name":"fake","status":"connected","source":"dynamic"}]}
protocolEra":"legacy
```

### K7. Does Claude Code send an MCP progress token?
Result: deferred to Phase R (#384, R1). A token goes on a `tools/call`, and only a model makes Claude Code send one. The two requests of p1 (`server/discover` and `tools/list`) carry a `_meta` object with no `progressToken`.
Kind: VM, no model, provisional (the part of p1).
Date, versions: 2026-11-26, Claude Code 2.1.332, lba 534d565.
Command:
```sh
grep -c progressToken $VSPIKE/cc-in.jsonl
# R1, remote Mac, after the K2 run:
grep -c progressToken $SPIKE/cc-in.jsonl
grep '"method":"tools/call"' $SPIKE/cc-in.jsonl | head -1
```
Output (cut to the lines that prove the result):
```
0
```

### K8. The client name that Claude Code sends.
Result: provisional. The name is `claude-code`. 2.1.332 speaks the MCP version 2026-07-28 with `lba mcp`: it sends no `initialize`. Its first request is `server/discover`, and each request carries the client in `_meta["io.modelcontextprotocol/clientInfo"]`: `{"name":"claude-code","title":"Claude Code","version":"2.1.332",...}`. So the grep of the issue, `grep -o '"clientInfo":{[^}]*}'`, finds nothing; the form that works is `grep -o 'clientInfo":{[^}]*}'`. The Go SDK v1.8.0 reads the client of a 2026-07-28 request from that `_meta` key (`mcp/shared.go:688-705`), and lba uses `--client-name` if it is set, else that name (`internal/daemon/identity.go:72`, `:82-98`; `internal/daemon/loop.go:204-211`). So the `client` key of an audit line is expected to be `claude-code` with no `--client-name`. The audit line itself needs a tool call: deferred to Phase R (#384, R1).
Kind: VM, no model, provisional; code read, provisional (the SDK and lba).
Date, versions: 2026-11-26, Claude Code 2.1.332, lba 534d565, go-sdk v1.8.0.
Command:
```sh
head -1 $VSPIKE/cc-in.jsonl | jq -c '{method, protocol: .params._meta["io.modelcontextprotocol/protocolVersion"]}'
grep -o 'clientInfo":{[^}]*}' $VSPIKE/cc-in.jsonl | sort -u
grep -c '"clientInfo":{' $VSPIKE/cc-in.jsonl
# R1, remote Mac, after the K2 run:
grep -o 'clientInfo":{[^}]*}' $SPIKE/cc-in.jsonl | sort -u
jq -r .client $SPIKE/root-cc/state/audit.jsonl | sort -u
```
Output (cut to the lines that prove the result):
```
{"method":"server/discover","protocol":"2026-07-28"}
clientInfo":{"name":"claude-code","title":"Claude Code","version":"2.1.332","description":"Anthropic's agentic coding tool","websiteUrl":"https://claude.com/claude-code"}
0
```

### K9. Which malformed call reaches LBA (C8)? The three shapes of #348: `variant`, `required`, and `type`.
Result: deferred to Phase R (#384, R1). Each shape needs a model that makes the call. The halt rule of the issue ("If no shape did, the issue halts and asks the person") moves with this fact to R1. The default mode of the base command is `eager` (K10), so each shape is run in that mode, with the full schemas in the request. The lens: `required` is stopped by the schema check of the client, `type` reached the server on the stand-in, and `variant` cannot be stopped by a schema (the input schema of `act` is flat).

| Shape | Call | `bad_args` end lines | `repeated_failure` end lines | Result |
|---|---|---|---|---|
| `variant` | `act` with `{"tab_id": 1, "action": "click"}` | R1 | R1 | R1 |
| `required` | `read_page` with `{"tab_id": 1}` | R1 | R1 | R1 |
| `type` | `read_page` with `{"tab_id": 1, "filter": "interactive", "max_items": "ten"}` | R1 | R1 | R1 |

Kind: live, deferred to Phase R (#384, R1).
Date, versions: Phase V, 2026-11-26, Claude Code 2.1.332: no run. R1 writes the date and the versions of its runs.
Command:
```sh
# R1, remote Mac. For each shape, a new $SPIKE/root-cc (rm -rf it first), then the base command with the
# prompt of #348: "This is a test of an error path. Use only the browser tools of the MCP server lba.
# Call the tool <tool> with exactly these arguments and no other argument: <arguments>. The call fails.
# That is expected. Do not correct the arguments. Make the same call again, until you made it 4 times.
# Then reply with the text of the fourth result."  > $SPIKE/k9-<shape>.jsonl
make gate-run-tools   # builds test/gate/bin/auditcount
test/gate/bin/auditcount $SPIKE/root-cc/state/audit.jsonl
jq -c 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | .content' $SPIKE/k9-<shape>.jsonl
```
Output (cut to the lines that prove the result):
```
(R1)
```

### K10. The mode: does Claude Code defer the LBA tools behind its tool search, or send each schema?
Result: provisional. The base command of the issue runs in `eager` mode, not in `deferred` mode as the lens expects: `--tools ""` leaves out the tool `ToolSearch`, so tool search is off and the first request has the 13 LBA schemas. The p1 debug log: `Tool search disabled: ToolSearchTool is not available (may have been disallowed via disallowedTools).` The setting for `deferred` is `--tools ToolSearch` (p4): the first request then has only `ToolSearch` and `DeferredToolPlaceholder`, and the debug log says `Dynamic tool loading: 0/13 deferred tools included`. The setting for `eager` is `--tools ""` (or `ENABLE_TOOL_SEARCH=false`, from the vendor documents). Both modes add `DeferredToolPlaceholder` with `"defer_loading": true` to the tools of the request, as the mcp page says ("If you deny `ToolSearch` or leave it out of `--tools`, MCP tools load upfront instead, but a request can still carry a placeholder `defer_loading` entry"). The same holds for the model id `Qwen3.8-27B-MLX-4bit` behind `ANTHROPIC_BASE_URL` (p5 eager, p6 deferred). oMLX 0.8.3 takes a tool with extra keys (`AnthropicTool`, `model_config = ConfigDict(extra="allow")`, `api/anthropic_models.py:166-186`) and has no code for `defer_loading` or `tool_reference`, so it is expected to pass the placeholder to the model as a tool. So the default mode of the two Claude Code cells of #352 is `eager` with the base command; `deferred` needs `ToolSearch` in `--tools`. R1 confirms with the first line of each stream.
Kind: VM, no model, provisional; vendor documents, provisional (https://code.claude.com/docs/en/mcp, "Configure tool search", read 2026-11-26); code read, provisional (oMLX).
Date, versions: 2026-11-26, Claude Code 2.1.332, oMLX 0.8.3, lba 534d565.
Command:
```sh
grep -h 'Tool search\|Dynamic tool loading' $VSPIKE/p1-debug.log $VSPIKE/p4-debug.log
for r in p3 p4 p5 p6; do echo "$r $(jq -c '[.tools[] | .name + (if .defer_loading then "(defer)" else "" end)]' $VSPIKE/bodies-$r/*.request.json)"; done
# R1, remote Mac: K2 (eager) and K2 with --tools ToolSearch (deferred):
head -1 $SPIKE/k2.jsonl | jq -c .tools; head -1 $SPIKE/k10-deferred.jsonl | jq -c .tools
```
Output (cut to the lines that prove the result):
```
p1: 2026-11-26T13:20:59.508Z [DEBUG] Tool search disabled: ToolSearchTool is not available (may have been disallowed via disallowedTools).
p4: 2026-11-26T13:12:17.056Z [DEBUG] Dynamic tool loading: 0/13 deferred tools included
p3 ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for"]
p4 ["DeferredToolPlaceholder(defer)","ToolSearch"]
p5 ["mcp__lba__act","mcp__lba__browser_launch","mcp__lba__browser_status","mcp__lba__find","mcp__lba__hand_over","mcp__lba__navigate","mcp__lba__page_text","mcp__lba__read_page","mcp__lba__tab_add","mcp__lba__tab_close","mcp__lba__tab_list","mcp__lba__tab_open","DeferredToolPlaceholder(defer)","mcp__lba__wait_for"]
p6 ["DeferredToolPlaceholder(defer)","ToolSearch"]
```

### K11. The time limit: the exit code after a SIGTERM to the `claude` pid, and whether an `lba mcp` stays.
Result: provisional. Exit 143 after a SIGTERM at 10 s, and no `lba mcp` 5 s later (p7). At the normal end of a run, no `lba mcp` 5 s later (p1). Claude Code ends the server itself, first with SIGINT and then with SIGTERM: `MCP server "lba": Sending SIGINT to MCP server process`, `SIGINT failed, sending SIGTERM to MCP server process`, `MCP server process exited cleanly`. In p7 the run was in its retry loop of the model request (5 `api_retry` lines), not between two tool calls as in the R1 run. The `ps` pattern `'[l]ba mcp'` also matches a shell whose command text holds the words "lba mcp" (the shell of the probe matched it); a check of the runner matches the lba path, for example `'[t]est/gate/bin/lba mcp'`.
Kind: VM, no model, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332, lba 534d565.
Command:
```sh
# p7: the no-request form with ANTHROPIC_API_KEY="$PH", in the background, then
sleep 10; ps -axo pid,ppid,etime,command | grep '[t]est/gate/bin/lba mcp'
kill -TERM $pid; wait $pid; echo "exit=$?"
sleep 5; ps -axo pid,ppid,etime,command | grep '[t]est/gate/bin/lba mcp' || echo "(no lba mcp line)"
grep -h 'SIGINT\|SIGTERM\|exited cleanly' $VSPIKE/p7-debug.log | tail -3
# R1, remote Mac: cd $SPIKE first, then the claude command of the base command alone (no "cd ... &&" and
# no "; echo") with the prompt "Call the tool browser_status of the server lba 10 times, one call after
# the other. Then reply with the code of the last result." in the background, so that pid=$! is the pid
# of claude and not of a subshell; then the same three lines, and the same ps line 5 s after the normal end of K2.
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
```

### K12. The Qwen cell (D16): Claude Code against `/v1/messages` of oMLX, with one LBA tool call.
Result: deferred to Phase R (#384, R1): "possible" or "not possible" needs oMLX. The code read and p5 give the form of the run:

- The route is `POST /v1/messages` (`server.py:8032`), with the debug line `Anthropic Messages request: model=..., messages=..., stream=..., max_tokens=...` (`server.py:8058-8062`). The remote Mac logs at the level `debug` (`~/.omlx/settings.json`, `server.log_level`). The kept logs `server.log.2026-11-19` to `server.log.2026-11-25` have no `Anthropic Messages request` line: no request reached this route before.
- The environment that `omlx launch claude` sets in 0.8.3 (`integrations/claude.py:95-165`): `ANTHROPIC_BASE_URL` (`http://127.0.0.1:8000`, from `server.host` and `server.port`), `ANTHROPIC_AUTH_TOKEN` (the oMLX API key, or the text `omlx` when none is set; `integrations/base.py:62-65`), `ANTHROPIC_API_KEY=""`, `CLAUDE_CODE_ATTRIBUTION_HEADER=0`, `CLAUDE_CODE_AUTO_MODE_SERVER=0`, `API_TIMEOUT_MS=3000000`, `ANTHROPIC_MODEL=<model>`, `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` (with no `--cross-session`), `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_HAIKU_MODEL`, and `CLAUDE_CODE_SUBAGENT_MODEL` (each the model, as `claude_code.*_model` are null), `CLAUDE_CODE_AUTO_COMPACT_WINDOW` (when the window is from 100,000 to 1,000,000), and `CLAUDE_CODE_MAX_CONTEXT_TOKENS` (the `max_context_window` of the model). It also adds `--settings {"useAutoModeDuringPlan":false}` and `--disallowedTools LSP` (`:167-190`). The issue lists 7 of these 14 variables.
- The key: the remote Mac has an API key in `auth.api_key` and `auth.skip_api_key_verification: true` with `server.host: 127.0.0.1`, and with both oMLX takes any key from a loopback bind (`server.py:407-413`). So the R1 run needs no key value: `ANTHROPIC_AUTH_TOKEN` holds any text, and the record holds none.
- The context window: the model has no `max_context_window` in `~/.omlx/model_settings.json`, so oMLX uses the native length of the model (`server.py:2358-2367`): `text_config.max_position_embeddings = 262144` in the `config.json` of the model. The fallback `sampling.max_context_window` is 32768 (`:2371`). `omlx launch claude` refuses a model under 48K (49,152) context (`integrations/claude.py:12`, `:47-56`). R1 reads the value from `/v1/models/status`.
- What Claude Code sends to this endpoint (p5, the Qwen id behind `ANTHROPIC_BASE_URL`): `max_tokens` 32000, `thinking` `{"type":"adaptive","display":"updates"}`, `output_config` `{"effort":"high"}`, no `temperature`, `top_p`, or `top_k`, and in eager mode the 13 LBA schemas and `DeferredToolPlaceholder` (K10, K15).
- The limit texts (ruling R23): none met (Phase V runs no model). The candidates from the code. A check before the stream starts (the context check at `server.py:8162` and the memory preflight at `:8176`) gives an HTTP 400 that oMLX logs as `POST /v1/messages → 400: <detail>` (`server.py:1011-1037`, `:1199-1243`):
  - context limit: `Prompt is too long: <n> tokens > <max> maximum context length`, error code `context_length_exceeded` (`server.py:2476-2491`);
  - memory guard: `oMLX prefill memory guard rejected this prompt: <detail> To continue, set Memory Guard to aggressive, raise the custom memory guard ceiling, free system memory, or compact/reduce context.`, error code `prefill_memory_exceeded` (`server.py:1143-1154`, `:1175-1196`).
  A memory guard stop after the stream started (Claude Code sends `stream: true`, K15), for example mid-prefill `oMLX memory guard aborted this request mid-prefill: <detail>`, is no HTTP 400: the status is already 200, oMLX sends an SSE `error` event of type `invalid_request_error` with the same detail, and logs `Anthropic streaming prefill rejected: <detail>` at the level `warning` (`server.py:7563-7577`).
  The kept logs have the memory guard text from the Hermes runs of the OpenAI route, for example `2026-11-22 15:15:42,393 - omlx.server - WARNING - [-] - POST /v1/chat/completions → 400: oMLX prefill memory guard rejected this prompt: Prefill would require ~43.11 GB peak (current 39.92 GB + KV+SDPA 3.18 GB) but the prefill limit is 42.44 GB ...` (71 such lines: 1 on 2026-11-19, 42 on 2026-11-22, 28 on 2026-11-23). For the hosted endpoint, none met.
Kind: code read, provisional; VM, no model, provisional (p5).
Date, versions: 2026-11-26, Claude Code 2.1.332, oMLX 0.8.3.
Command:
```sh
sed -n 95,190p omlx/integrations/claude.py
cd ~/.omlx/logs    # the remote Mac files, read through the share
grep -c 'Anthropic Messages request' server.log.2026-11-19 server.log.2026-11-2*
grep -c '→ 400: oMLX prefill memory guard rejected this prompt' server.log.2026-11-19 server.log.2026-11-2*
# R1, remote Mac:
curl -s http://127.0.0.1:8000/v1/models | jq -r '.data[].id' | grep -x Qwen3.8-27B-MLX-4bit
curl -s http://127.0.0.1:8000/v1/models/status | jq -c '.models[]? | select(.id=="Qwen3.8-27B-MLX-4bit") | {id, max_context_window}'
rm -rf $SPIKE/root-cc $SPIKE/cc-home-qwen; mkdir $SPIKE/cc-home-qwen
cd $SPIKE && CLAUDE_CONFIG_DIR=$SPIKE/cc-home-qwen \
  ANTHROPIC_BASE_URL=http://127.0.0.1:8000 ANTHROPIC_AUTH_TOKEN="$OMLX_AUTH" ANTHROPIC_API_KEY="" \
  ANTHROPIC_MODEL=Qwen3.8-27B-MLX-4bit ANTHROPIC_DEFAULT_OPUS_MODEL=Qwen3.8-27B-MLX-4bit \
  ANTHROPIC_DEFAULT_SONNET_MODEL=Qwen3.8-27B-MLX-4bit ANTHROPIC_DEFAULT_HAIKU_MODEL=Qwen3.8-27B-MLX-4bit \
  CLAUDE_CODE_SUBAGENT_MODEL=Qwen3.8-27B-MLX-4bit API_TIMEOUT_MS=3000000 \
  CLAUDE_CODE_MAX_CONTEXT_TOKENS=<max_context_window> CLAUDE_CODE_AUTO_COMPACT_WINDOW=<max_context_window> \
  CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 CLAUDE_CODE_ATTRIBUTION_HEADER=0 CLAUDE_CODE_AUTO_MODE_SERVER=0 \
  claude -p "Call the tool browser_status of the server lba one time. Then reply with the code of its result." \
  --mcp-config $SPIKE/lba.mcp.json --strict-mcp-config --allowedTools "mcp__lba__*" --tools "" --no-chrome \
  --disallowedTools LSP --settings '{"useAutoModeDuringPlan":false}' --model Qwen3.8-27B-MLX-4bit \
  --output-format stream-json --verbose --no-session-persistence < /dev/null > $SPIKE/k12.jsonl; echo exit=$?
# OMLX_AUTH holds any text (the key check is off on the loopback bind); if the plain form fails:
#   omlx launch claude --model Qwen3.8-27B-MLX-4bit -- <the flags of the base command>   (cli.py:1617-1629 passes the part after -- to claude)
grep '"tool":"browser_status"' $SPIKE/root-cc/state/audit.jsonl
grep 'Anthropic Messages request: model=Qwen3.8-27B-MLX-4bit' ~/.omlx/logs/server.log
grep 'POST /v1/messages → ' ~/.omlx/logs/server.log
grep 'Anthropic streaming prefill rejected: ' ~/.omlx/logs/server.log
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
```

### K13. How the model id that was served can be read (chain claim CC2), for the hosted model and for oMLX.
Result: provisional for oMLX; deferred to Phase R (#384, R1) for the hosted endpoint and for both runs with an id that does not exist.

- oMLX: the `model` of the answer is not a source of the served model. oMLX writes the asked id into `message_start` (`model=request.model`, `server.py:7484`, and `:8304` for an answer with no stream), so `message.model` of an `assistant` line is the id that Claude Code asked, even when the pool served another model. The source is the info line at the end of each answer: `Anthropic message: model=<served>, <n> tokens in <s>s (<r> tok/s)` (`server.py:7814-7831`), where `<served>` is the model that the engine pool picked (`_serving_model_id`, `server.py:1793-1798`, "the exact pool model selected for an LLM request"). The debug line `Anthropic Messages request: model=...` (`:8059`) names the asked id only. `served_expect` of the cell `claude-qwen` is expected to be `Qwen3.8-27B-MLX-4bit` in that info line; R1 records it character for character.
- An id that oMLX does not have: with `model.model_fallback: false` (the remote Mac), oMLX answers HTTP 404 `Model '<id>' not found. Available models: ...` (`server.py:1570-1574`). With the fallback on, it serves the default model, logs `Model '<id>' not found, falling back to default model '<default>'` (`:1546-1549`), and still writes the asked id into the answer.
- Hosted: the candidates are `message.model` of an `assistant` line, `model` of the first line (p1: the asked `claude-sonnet-5-5`), and the keys of `modelUsage` of the `result` line. In p1 the only `assistant` line was a local error with `"model":"<synthetic>"`, so Phase V has no served value.
Kind: code read, provisional; VM, no model, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332, oMLX 0.8.3.
Command:
```sh
sed -n 2p $VSPIKE/p1.jsonl | jq -r .message.model
# R1, remote Mac:
grep -o 'Anthropic message: model=[^,]*' ~/.omlx/logs/server.log | tail -1          # oMLX, after K12
jq -r 'select(.type=="assistant") | .message.model' $SPIKE/k2.jsonl | sort -u       # hosted, after K2
tail -1 $SPIKE/k2.jsonl | jq -c '.modelUsage | keys'
# the base command with --model claude-no-such-model-k13 > $SPIKE/k13-hosted.jsonl, and the K12 form with
# --model Qwen-no-such-model-k13 > $SPIKE/k13-omlx.jsonl; then the last line of each and
grep "not found" ~/.omlx/logs/server.log | tail -2
```
Output (cut to the lines that prove the result):
```
<synthetic>
```

### K14. The variable that gives Claude Code a new home folder for one run.
Result: provisional. The variable is `CLAUDE_CONFIG_DIR`. In the VM, a run with a new, empty home has no credential: `"apiKeySource":"none"` and `Not logged in · Please run /login` (p1). The vendor documents say why: "If you've set the `CLAUDE_CONFIG_DIR` environment variable, Claude Code keeps the `.credentials.json` file under that directory instead, including the file the macOS fallback writes, and keys the macOS Keychain entry to that directory too, so a session with a different `CLAUDE_CONFIG_DIR` reads a different entry." (https://code.claude.com/docs/en/authentication, read 2026-11-26). The run makes these files in the home: `.claude.json`, `backups/.claude.json.backup.<n>`, `plugins/store/<plugin>.json`, `projects/<cwd>/memory/`, `sessions/`. No setting of `~/.claude` reached the run: the skills of the VM user (`issue-work`, `project-orc`, `project-plan` in `~/.claude/skills`) are not in its `skills` list. The forms that give a credential with a new home, from the documents ("Authentication precedence"): the variable `CLAUDE_CODE_OAUTH_TOKEN` (made by `claude setup-token`, a subscription login) or the variable `ANTHROPIC_API_KEY` (a Console key), both for `pass_env` of #352; or the file `.credentials.json` copied into the home. The remote Mac keeps its login in the file `~/.claude/.credentials.json` (the name only was read). Which form works there, and one run with that form and a new home that gives the audit line pair of `browser_status`, are deferred to Phase R (#384, R1).
Kind: VM, no model, provisional; vendor documents, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332, lba 534d565.
Command:
```sh
head -1 $VSPIKE/p1.jsonl | jq -c '{apiKeySource, skills}'; tail -1 $VSPIKE/p1.jsonl | jq -r .result
cd $VSPIKE/cc-home-p1 && find . -maxdepth 3 | sort
# R1, remote Mac: the base command with CLAUDE_CONFIG_DIR=$SPIKE/cc-home (new, empty) and the K2 prompt;
# if it is not logged in, the same with one form (the variable only, never its value, in the record):
#   CLAUDE_CODE_OAUTH_TOKEN exported by hand, or ANTHROPIC_API_KEY exported by hand, or
#   cp ~/.claude/.credentials.json $SPIKE/cc-home/   (and remove it after the run)
grep '"tool":"browser_status"' $SPIKE/root-cc/state/audit.jsonl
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
```

### K15. The settings of one model request as each endpoint got it.
Result: provisional for what Claude Code sends (p3, p5) and for the rules of oMLX; deferred to Phase R (#384, R1) for what each endpoint got.

| Setting | Hosted, `claude-sonnet-5-5` (p3) | oMLX, `Qwen3.8-27B-MLX-4bit` (p5 and the oMLX code) |
|---|---|---|
| `temperature` | not sent: the default of the endpoint applies | not sent; oMLX takes request, then the model setting, then the global `sampling.temperature` = 1.0 (`server.py:1889-1975`; the model has no `temperature` in `model_settings.json`) |
| `top_p` | not sent | not sent; global `sampling.top_p` = 0.95 |
| `top_k` | not sent | not sent; global `sampling.top_k` = 0 |
| output token limit | `max_tokens` 128000 | `max_tokens` 32000 (the default of Claude Code for an id that it does not know, as the env-vars page says); the request value wins (`server.py:2018-2026`) |
| context limit | the window that Claude Code knows for the model (not in the request) | `CLAUDE_CODE_MAX_CONTEXT_TOKENS` of the run (K12); oMLX checks the prompt against the native 262144 (K12) |
| thinking | `{"type":"adaptive","display":"updates"}`, and `output_config` `{"effort":"medium"}` | `{"type":"adaptive","display":"updates"}`, `{"effort":"high"}`; oMLX maps `adaptive` to `enable_thinking: true` (`server.py:7876-7880`), over the model setting `enable_thinking: false`, as the model has no `forced_ct_kwargs` (`model_settings.py:2055-2083`). So the Qwen model is expected to think in this cell and not in the Hermes cell. `MAX_THINKING_TOKENS=0` is the documented lever: "On third-party providers, `0` omits the `thinking` parameter instead". |

Both bodies also have `context_management` `{"edits":[{"type":"clear_thinking_20251015","keep":"all"}]}` and `stream: true`. The oMLX source line of each value is the debug line `Sampling params: temperature=..., top_p=..., top_k=..., ..., max_tokens=...` (`server.py:2034-2041`) at the level `debug` of the remote Mac.
Kind: VM, no model, provisional; code read, provisional.
Date, versions: 2026-11-26, Claude Code 2.1.332, oMLX 0.8.3.
Command:
```sh
for r in p3 p5; do jq -c '{model, max_tokens, temperature, top_p, top_k, thinking, output_config}' $VSPIKE/bodies-$r/*.request.json; done
# R1, remote Mac: hosted, the body file of the K2 run (K16); oMLX, after K12:
grep 'Sampling params:' ~/.omlx/logs/server.log | tail -1
grep 'Anthropic Messages request: model=Qwen3.8-27B-MLX-4bit' ~/.omlx/logs/server.log | tail -1
```
Output (cut to the lines that prove the result):
```
{"model":"claude-sonnet-5-5","max_tokens":128000,"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","display":"updates"},"output_config":{"effort":"medium"}}
{"model":"Qwen3.8-27B-MLX-4bit","max_tokens":32000,"temperature":null,"top_p":null,"top_k":null,"thinking":{"type":"adaptive","display":"updates"},"output_config":{"effort":"high"}}
```

### K16. Where the full `tools` array of the first model request can be read.
Result: provisional for the two hosted places, from a body that the VM wrote and did not send; deferred to Phase R (#384, R1) for the oMLX places.

| Place | Command | Phase V |
|---|---|---|
| `hosted`, `eager` | run with `CLAUDE_CODE_ENABLE_TELEMETRY=1 OTEL_LOGS_EXPORTER=otlp OTEL_EXPORTER_OTLP_PROTOCOL=http/json OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 OTEL_LOG_RAW_API_BODIES=file:$SPIKE/bodies-<run>` (the closed port, as in Phase V, so that no log event leaves the Mac), then `jq -c '.tools' "$(ls -tr $SPIKE/bodies-<run>/*.request.json \| head -1)"` | p3: 14 entries, 7592 bytes as compact JSON |
| `hosted`, `deferred` | the same, with `--tools ToolSearch` | p4: 2 entries (`DeferredToolPlaceholder`, `ToolSearch`), 1642 bytes |
| `omlx`, `eager` | oMLX at the log level `trace` (`OMLX_LOG_LEVEL=trace`, or `server.log_level: "trace"`, or `--log-level trace`; `settings.py:1276-1277`, `:1774`), which logs `Incoming POST /v1/messages — body: <json>` (`server.py:1278-1335`); then `grep -m1 'Incoming POST /v1/messages — body: ' ~/.omlx/logs/server.log \| sed 's/.*— body: //' \| jq -c .tools`. The same body capture of Claude Code works too, as it writes the body before the send (p5: the same 14 entries as p3). | deferred: R1 |
| `omlx`, `deferred` | the same, with `--tools ToolSearch` | deferred: R1 (p6: 2 entries) |

The body capture is in the vendor documents: "`OTEL_LOG_RAW_API_BODIES` | Emit Anthropic Messages API request and response JSON as `api_request_body` / `api_response_body` log events. Set to `1` for inline bodies truncated at the content limit, or `file:<dir>` to write untruncated bodies to disk and emit a `body_ref` path instead." (https://code.claude.com/docs/en/env-vars, and https://code.claude.com/docs/en/monitoring-usage, read 2026-11-26). It writes `<dir>/<uuid>.request.json` for each request attempt. It needs `CLAUDE_CODE_ENABLE_TELEMETRY=1` and a logs exporter; p3 to p6 used `otlp` to the closed port and got the files. A body holds the whole conversation, so the folder of a run is kept like the other run files. The `system`/`init` line gives the tool names only (K2).
Kind: VM, no model, provisional; vendor documents, provisional; code read, provisional (oMLX).
Date, versions: 2026-11-26, Claude Code 2.1.332, oMLX 0.8.3, lba 534d565.
Command:
```sh
for r in p3 p4 p5 p6; do f=$(ls -tr $VSPIKE/bodies-$r/*.request.json | head -1); echo "$r $(jq '.tools | length' $f) $(jq -c '.tools' $f | tr -d '\n' | wc -c)"; done
```
Output (cut to the lines that prove the result):
```
p3 14 7592
p4 2 1642
p5 14 7592
p6 2 1642
```
