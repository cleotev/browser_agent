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
# mode eager, and the env block: it is the form that a stranger runs (plan 4.5; plan 4.6,
# Q8 (a)).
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

# The guard comes before any write. The path of the stage and the list of the shares tell
# the stranger guest. The model of the computer does not, because this VM of the author is
# a tart guest too.
refuse() {
  echo "t8_run.sh: this computer is not the stranger guest of gate step S1 (test/acceptance/m5/STRANGER.md, part 2): nothing changed" >&2
  exit 1
}
stage=$(cd "$(dirname "$0")" && pwd)
shares="/Volumes/My Shared Files"
[ "$stage" = "$shares/stage" ] || refuse
[ "$(ls "$shares" 2> /dev/null | tr '\n' ' ')" = "out stage " ] || refuse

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
# The limit is the alarm of the guest scripts of #482 (limit in
# test/investigate/m5/k14_guest.sh): perl sets an alarm of 300 seconds and becomes the
# client, so the alarm ends the client itself (exit 142), and no second process stays to
# hold the output of tart exec after the run.
rc=0
/usr/bin/perl -e 'alarm shift; exec @ARGV or exit 127' 300 \
  claude -p "$prompt" --model "${LBA_STRANGER_MODEL:-claude-sonnet-5-5}" --output-format stream-json --verbose \
  --no-session-persistence --no-chrome --allowedTools "mcp__lba__*" \
  < /dev/null > "$out/runs/$task-$n.client.jsonl" 2> "$out/runs/$task-$n.client.err" || rc=$?
tail -c +"$((before + 1))" "$log" > "$out/runs/$task-$n.log"
lines=$(($(wc -l < "$out/runs/$task-$n.log")))
echo "t8_run.sh: $task run $n: client exit $rc, $lines log lines"
