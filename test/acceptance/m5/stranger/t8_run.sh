#!/bin/sh
# t8_run.sh <task id> <run number>: one T8 run of the stranger test, in the guest.
# An instrument of gate step S1 (test/acceptance/m5/STRANGER.md, part 4). It runs only in
# the stranger guest of part 2: a tart guest whose shares are only out and stage, from the
# stage share. On any other computer it prints one line, changes nothing, and exits 1.
#
# It reads the prompt of the task from t8.json beside it (in the stage, the task file of
# M3 that part 1 copies), puts the server address in the place of $base, and runs Claude
# Code with the user entry that the quick start made. The claude line is the line of the
# M3 template (test/acceptance/m3/clients/claude/client.json) without --mcp-config,
# --strict-mcp-config, --setting-sources "", --disable-slash-commands, the --tools "" of the
# mode eager, and the env block: it is the form that a stranger runs (plan 4.6, Q8 (a)).
# It stops the client after 300 seconds, the limit of the cell claude-sonnet of
# test/acceptance/m3/cells.json, and writes the lines that the page server logged in the
# run to runs/<task id>-<run number>.log of the out share.
#
#   LBA_STRANGER_OUT    the out share in the guest; the page server logs to server.log there
#   LBA_STRANGER_BASE   the address of the page server, by default http://127.0.0.1:8765
#   LBA_STRANGER_MODEL  the model, by default claude-sonnet-5-5
# The credential of the person comes from ~/.lba-stranger-env (part 2). No line prints it.
#
# Exit: 0 after the run, whatever the client did, because the check rows judge the run;
# 1 on a computer that is not the stranger guest, or with no server log; 2 on bad usage.
set -eu
usage() { echo "usage: t8_run.sh <task id> <run number>" >&2; exit 2; }
[ $# -eq 2 ] || usage
task=$1
n=$2
case $n in '' | *[!0-9]*) usage ;; esac

# The guard comes before any write. This VM of the author is a tart guest too, so the
# model of the computer alone does not tell the stranger guest.
stage=$(cd "$(dirname "$0")" && pwd)
shares="/Volumes/My Shared Files"
model=$(/usr/sbin/sysctl -n hw.model 2> /dev/null || true)
case $model in VirtualMac*) ;; *) model= ;; esac
if [ -z "$model" ] || [ "$stage" != "$shares/stage" ] || [ "$(ls "$shares" 2> /dev/null | tr '\n' ' ')" != "out stage " ]; then
  echo "t8_run.sh: this computer is not the stranger guest of gate step S1 (test/acceptance/m5/STRANGER.md, part 2): nothing changed" >&2
  exit 1
fi

[ -n "${LBA_STRANGER_OUT:-}" ] || { echo "t8_run.sh: set LBA_STRANGER_OUT to the out share" >&2; exit 2; }
out=$LBA_STRANGER_OUT
base=${LBA_STRANGER_BASE:-http://127.0.0.1:8765}
log=$out/server.log
[ -f "$log" ] || { echo "t8_run.sh: no $log: start the page server first (STRANGER.md, part 4)" >&2; exit 1; }
prompt=$(/usr/bin/jq -r --arg id "$task" --arg base "$base" \
  '.[] | select(.id == $id) | .prompt | gsub("\\$base"; $base)' "$stage/t8.json")
[ -n "$prompt" ] || { echo "t8_run.sh: no task $task in $stage/t8.json" >&2; exit 2; }
mkdir -p "$out/runs"
if [ -f "$HOME/.lba-stranger-env" ]; then . "$HOME/.lba-stranger-env"; fi

before=$(wc -c < "$log")
claude -p "$prompt" --model "${LBA_STRANGER_MODEL:-claude-sonnet-5-5}" --output-format stream-json --verbose \
  --no-session-persistence --no-chrome --allowedTools "mcp__lba__*" \
  < /dev/null > "$out/runs/$task-$n.client.jsonl" 2> "$out/runs/$task-$n.client.err" &
pid=$!
# The watcher stops the client at the limit. It looks at the client each second and
# writes to /dev/null, so no process of it holds the output of tart exec after the client
# ends: a "sleep 300" that outlives the client would make each run last 300 seconds.
# It sends a signal only while the client still runs, so a pid that the system gave to
# another process after the client ended gets none, and a client that is still there 10
# seconds after TERM gets KILL, so the run ends at the limit.
(
  i=0
  while [ "$i" -lt 300 ] && kill -0 "$pid" 2> /dev/null; do
    sleep 1
    i=$((i + 1))
  done
  if kill -0 "$pid" 2> /dev/null; then
    kill "$pid" 2> /dev/null || true
    j=0
    while [ "$j" -lt 10 ] && kill -0 "$pid" 2> /dev/null; do
      sleep 1
      j=$((j + 1))
    done
    if kill -0 "$pid" 2> /dev/null; then kill -9 "$pid" 2> /dev/null || true; fi
  fi
) > /dev/null 2>&1 &
watch=$!
rc=0
wait "$pid" || rc=$?
wait "$watch" 2> /dev/null || true
tail -c +"$((before + 1))" "$log" > "$out/runs/$task-$n.log"
lines=$(($(wc -l < "$out/runs/$task-$n.log")))
echo "t8_run.sh: $task run $n: client exit $rc, $lines log lines"
