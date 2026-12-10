#!/bin/bash
# Row K5 of the M5 investigation kit (#482): the quarantine attribute and a quarantined
# copy, in the tart guest (plan AM3 and AM34). run.sh runs it: in place when run.sh is
# in the guest, else through tart exec. README.md in this folder has the row.
#
# Usage: k5_guest.sh [<port> [<server log> [<out folder>]]]
#
# <port> is the port of a page server on 127.0.0.1 of this computer that has the gate
# archives (the asset routes of test/server), and <server log> is its log file. With no
# port, the script starts a server of its own from the folder of the gate tools. <out
# folder> gets the evidence. The default is a new folder ~/lba-gate-evidence/m5/k5-guest-<UTC>.
#
# It prints one line "K5 <key>=<value>" for each fact, and "K5 FAIL <text>" for a failed
# check. It exits 1 with one line when this computer is no guest: hw.model must start with
# VirtualMac, so the row never runs on the host. It exits 1 when a step could not run.
#
# What it changes: a new folder below the temp folder, a scratch home and root below the
# temp folder (scratch prepare), and the out folder. The quarantine attribute goes only on
# a copy in the new folder. It presses no button that opens or allows the program: a dialog
# of macOS gets a press on Done, Cancel, or OK, and no other.
#
# M1_BIN  The folder of the gate tools: scratch, uidrive, server, and release/v0.5.0. The
#         default is test/gate/bin of this repository.

set -u

MODEL=$(/usr/sbin/sysctl -n hw.model 2> /dev/null)
case $MODEL in
  VirtualMac*) ;;
  *)
    printf 'k5_guest.sh: this computer is no guest (hw.model %s), and row K5 never runs on the host\n' "${MODEL:-unknown}" >&2
    exit 1
    ;;
esac

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)
BIN=${M1_BIN:-$ROOT/test/gate/bin}
PORT=${1:-}
LOG=${2:-}
OUT=${3:-$HOME/lba-gate-evidence/m5/k5-guest-$(date -u +%Y%m%dT%H%M%SZ)}
VERSION=0.5.0
NAME=lba-$VERSION-darwin-arm64.tar.gz
WORK=
SERVER_PID=
CHROME_PID=
STARTED=0 # 1 after scratch prepare, so the exit hook stops that Chrome.
DIALOGS=  # The pids that showed a new window, split by spaces.

emit() { printf 'K5 %s=%s\n' "$1" "$(printf '%s' "${2:-not measured: no value}" | tr '\n' ' ' | sed "s|$HOME|~|g")"; }

bad() { printf 'K5 FAIL %s\n' "$*"; }

die() {
  printf 'k5_guest.sh: %s\n' "$*" >&2
  exit 1
}

at_exit() {
  if [ "$STARTED" = 1 ]; then
    "$BIN/scratch" stop > /dev/null 2>&1 || true
  fi
  if [ -n "$SERVER_PID" ]; then
    kill -TERM "$SERVER_PID" 2> /dev/null || true
  fi
  [ -z "$WORK" ] || rm -rf -- "$WORK"
}
trap at_exit EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

for tool in scratch uidrive server; do
  [ -x "$BIN/$tool" ] || die "no tool $BIN/$tool"
done
[ -f "$BIN/release/v$VERSION/$NAME" ] || die "no gate archive $BIN/release/v$VERSION/$NAME: run make gate-archive"
[ -f "$ROOT/extension/dist/worker.js" ] || die "no extension/dist/worker.js: run make build"
mkdir -p -- "$OUT" || die "no folder $OUT"

emit macos "$(/usr/bin/sw_vers -productVersion)"
emit model "$MODEL"
# The two settings of macOS that decide what a quarantined file meets.
emit gatekeeper "$(/usr/sbin/spctl --status 2>&1), $(/usr/bin/csrutil status 2>&1)"

# The server: that of the caller, or one of this script.
if [ -z "$PORT" ]; then
  LOG=$OUT/server.log
  : > "$OUT/server.err"
  "$BIN/server" --addr 127.0.0.1:0 --pages "$ROOT/test/pages" --log "$LOG" --assets "$BIN/release" \
    < /dev/null > /dev/null 2> "$OUT/server.err" &
  SERVER_PID=$!
  n=0
  while [ -z "$PORT" ]; do
    [ "$n" -lt 100 ] || die "no port in $OUT/server.err"
    sleep 0.1
    n=$((n + 1))
    PORT=$(sed -n 's|^listening on http://127\.0\.0\.1:\([0-9][0-9]*\)$|\1|p' "$OUT/server.err")
  done
fi
[ -n "$LOG" ] || die "a port with no server log"

BASE=${TMPDIR:-/tmp}
BASE=${BASE%/}
WORK=$(mktemp -d "$BASE/lba-k5.XXXXXX") || die "no new folder"

# === The windows of macOS ===

# system_agents prints the pids of the agents that show the dialogs of Gatekeeper and of
# the system. Only a window of one of them gets a press in step 5.
system_agents() {
  /usr/bin/pgrep -x CoreServicesUIAgent
  /usr/bin/pgrep -x UserNotificationCenter
  /usr/bin/pgrep -x SecurityAgent
}

# agents prints the pids whose new windows the row records: the front pid, and the
# system agents. The front pid can be any app of the person, so it is a record only.
agents() {
  "$BIN/uidrive" front 2> /dev/null
  system_agents
}

# snap writes "<pid> <window id>" for each window on the screen of each agent.
snap() {
  local pid
  for pid in $(agents | sort -u); do
    [ "$pid" != "$CHROME_PID" ] || continue
    "$BIN/uidrive" windows "$pid" 2> /dev/null | grep 'onscreen=true' | sed -n "s/^id=\([0-9]*\) .*/$pid \1/p"
  done | sort -u
}

# dialogs <tag> <before file> prints what each new window shows, and keeps its tree and
# one image. A new window is one that the before file does not have.
dialogs() {
  local tag=$1 before=$2 after pid id found= text
  after=$OUT/$tag-windows.txt
  snap > "$after"
  while read -r pid id; do
    [ -n "$pid" ] || continue
    grep -qxF -- "$pid $id" "$before" && continue
    "$BIN/uidrive" list "$pid" > "$OUT/$tag-$pid.ax" 2> /dev/null || true
    "$BIN/uidrive" shot "$pid" "$OUT/$tag-$pid-$id.png" "$id" > /dev/null 2>&1 || true
    text=$(grep -E 'role=AX(StaticText|Button|TextArea) ' "$OUT/$tag-$pid.ax" | sed 's/ frame=.*//; s/^\[[0-9]*\] //; s/ depth=[0-9]*//' | cut -c1-300 | tr '\n' '/' | sed 's|/$||; s|/| / |g')
    found="$found window $id of $(/bin/ps -o comm= -p "$pid" | sed 's|.*/||') (pid $pid): ${text:-no text read}, image $tag-$pid-$id.png."
    # No press goes to an app that only was in front.
    if system_agents | grep -qx -- "$pid"; then
      case " $DIALOGS " in *" $pid "*) ;; *) DIALOGS="$DIALOGS $pid" ;; esac
    fi
  done < "$after"
  printf '%s' "${found:-no new window}"
}

# === Step 1: the download ===

/usr/bin/curl -fsS -o "$WORK/$NAME" "http://127.0.0.1:$PORT/release/v$VERSION/$NAME" || die "curl of the gate archive failed"
attr=$(/usr/bin/xattr -l "$WORK/$NAME" 2>&1)
emit xattr_archive "${attr:-no attribute}"
/usr/bin/tar -xzf "$WORK/$NAME" -C "$WORK" lba || die "tar of the gate archive failed"
grep -aq LBA_TEST_CHROME_HOME "$WORK/lba" || die "the lba of the gate archive has no tag lbatest"
attr2=$(/usr/bin/xattr -l "$WORK/lba" 2>&1)
emit xattr_lba "${attr2:-no attribute}"
case "$attr$attr2" in
  *com.apple.quarantine*) bad "curl or tar set the quarantine attribute on macOS $(/usr/bin/sw_vers -productVersion): the issue halts for the person (plan AM34)" ;;
esac
emit codesign "$(/usr/bin/codesign -dv "$WORK/lba" 2>&1 | sed "s|/private$WORK|<folder>|g; s|$WORK|<folder>|g" | tr '\n' ',' | sed 's/,$//; s/,/, /g')"
rc=0
spctl=$(/usr/sbin/spctl --assess --type execute -vv "$WORK/lba" 2>&1) || rc=$?
emit spctl "exit $rc: $(printf '%s' "$spctl" | sed "s|$WORK|<folder>|g" | tr '\n' ',' | sed 's/,$//; s/,/, /g')"

# === Step 2: the program runs ===

rc=0
text=$("$WORK/lba" 2>&1) || rc=$?
emit run "exit $rc, first line: $(printf '%s\n' "$text" | head -n 1)"
case "$rc:$text" in
  2:'usage: lba'*) ;;
  *) bad "the downloaded lba did not run on macOS $(/usr/bin/sw_vers -productVersion) (exit $rc): the issue halts for the person (plan AM34)" ;;
esac

# === Step 3: a copy with the attribute, from the shell ===

COPY=$WORK/lba-quarantined
cp -- "$WORK/lba" "$COPY" || die "no copy"
value="0081;$(printf '%x' "$(date +%s)");curl;"
/usr/bin/xattr -w com.apple.quarantine "$value" "$COPY" || die "xattr -w failed on the copy"
emit q_attr "$(/usr/bin/xattr -l "$COPY" 2>&1)"
snap > "$OUT/before-shell.txt"
rc=0
# The limit of 20 s: SIGALRM ends a copy that waits on a dialog, with the exit code 142.
text=$(/usr/bin/perl -e 'alarm shift; exec @ARGV or exit 127' 20 "$COPY" 2>&1) || rc=$?
sig=none
[ "$rc" -le 128 ] || sig=$(kill -l $((rc - 128)) 2> /dev/null || printf '%s' $((rc - 128)))
emit q_run "exit $rc, signal $sig, output: $(printf '%s\n' "$text" | head -n 3 | sed "s|$WORK|<folder>|g" | tr '\n' ' ')"
sleep 4
emit q_dialog "$(dialogs shell "$OUT/before-shell.txt")"

# === Step 4: Chrome starts the copy as the host ===

exports=$("$BIN/scratch" prepare --home "$BASE/lba-gate/home-k5" --root "$BASE/lba-gate/root-k5" --out "$OUT") || die "scratch prepare failed"
eval "$exports"
STARTED=1
EXT=$OUT/ext-k5
rm -rf -- "$EXT"
rsync -a --exclude=/node_modules "$ROOT/extension/" "$EXT/" || die "no copy of the extension"
line="const TAP = \"http://127.0.0.1:$PORT/gate-tap/\";"
sed "s|^const TAP = \".*|$line|" "$ROOT/test/gate/tap/gate_tap.js" > "$EXT/dist/gate_tap.js" || die "no tap"
{ printf 'import "./gate_tap.js";\n' && cat -- "$EXT/dist/worker.js"; } > "$EXT/dist/worker.js.tap" && mv -f -- "$EXT/dist/worker.js.tap" "$EXT/dist/worker.js" ||
  die "no worker with the tap in the copy"
/usr/bin/jq --arg host "http://127.0.0.1:$PORT/*" 'del(.content_security_policy) | .host_permissions = ((.host_permissions // []) + [$host])' "$EXT/manifest.json" > "$EXT/manifest.json.tap" &&
  mv -f -- "$EXT/manifest.json.tap" "$EXT/manifest.json" || die "the manifest of the copy is not JSON"
"$BIN/scratch" setup --ext "$EXT" > "$OUT/setup.out" 2> "$OUT/setup.err" || die "scratch setup failed, see setup.err"
# The lba of the download, with the tag, writes the file below the scratch home.
"$WORK/lba" register > /dev/null 2> "$OUT/register.err" || die "lba register failed, see register.err"
REG="$LBA_TEST_CHROME_HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/lba.host.json"
/usr/bin/jq --arg p "$COPY" '.path = $p' "$REG" > "$REG.k5" && mv -f -- "$REG.k5" "$REG" || die "the registration file is not JSON"
snap > "$OUT/before-chrome.txt"
from=$(wc -c < "$LOG" | tr -d ' ')
CHROME_PID=$("$BIN/scratch" start --owner $$ 2> "$OUT/start.err") || die "scratch start failed, see start.err"
text=
n=0
while [ "$n" -lt 90 ]; do
  row=$(tail -c "+$((from + 1))" "$LOG" | sed -n 's|.*"path":"/gate-tap/\(stored/[^"]*\)".*|\1|p' | grep '/key=host_error/value=' | head -n 1)
  if [ -n "$row" ]; then
    text=$(printf '%s\n' "${row#*/value=}" | sed 's|/.*||' | /usr/bin/perl -pe 's/%([0-9A-Fa-f]{2})/chr(hex($1))/ge' | /usr/bin/jq -r '.message' 2> /dev/null)
    break
  fi
  n=$((n + 1))
  sleep 0.5
done
# With no fault text, the record says whether the copy runs as the host of this Chrome.
runs=no
/usr/bin/pgrep -P "$CHROME_PID" -f "$COPY" > /dev/null 2>&1 && runs=yes
emit host_error "${text:-no stored line of host_error in 45 s}, and the copy runs as a child of the scratch Chrome: $runs"
sleep 3
emit h_dialog "$(dialogs chrome "$OUT/before-chrome.txt")"
"$BIN/uidrive" shot "$CHROME_PID" "$OUT/chrome.png" > /dev/null 2>&1 || true

# === Step 5: close each dialog, remove the copy, stop the Chrome ===

closed=
for pid in $DIALOGS; do
  for name in Done Cancel OK; do
    if "$BIN/uidrive" press "$pid" --role AXButton --name "$name" > /dev/null 2>&1; then
      closed="$closed $name (pid $pid)"
      sleep 1
    fi
  done
done
emit closed "${closed:-no dialog of a system agent had a button Done, Cancel, or OK to press}"
rm -f -- "$COPY"
rc=0
"$BIN/scratch" stop --pass > "$OUT/stop.out" 2>&1 || rc=$?
STARTED=0
emit cleanup "the copy removed, scratch stop --pass exit $rc"
[ "$rc" = 0 ] || die "scratch stop --pass failed, see stop.out"
exit 0
