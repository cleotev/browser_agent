#!/bin/bash
# Row K14 of the M5 investigation kit (#482): the read of Local State and the write of the
# registration file with no Full Disk Access, in the tart guest (plan D29 and AM63, #465).
# run.sh runs it. README.md in this folder has the row.
#
# Usage: k14_guest.sh --in-place|--clone [<out folder>]
#
# --in-place runs only what changes no setting: part 1 (the Full Disk Access rows of the
#            two TCC databases, read only) and the two commands of part 2 in the context of
#            the caller, which it names. It gives no grant and takes none away. If macOS
#            shows a prompt for a command, it records it and presses the button that gives
#            no grant.
# --clone    runs each part. It is only for a clone of the guest image that goes after the
#            row, through tart exec: part 3 takes the Full Disk Access of Terminal away,
#            and part 4 gives it by real clicks in System Settings, and it ends Terminal.
#            K14_PASSWORD is the password of the guest account for the question of System
#            Settings, by default admin.
#
# It prints one line "K14 <key>=<value>" for each fact, and "K14 FAIL <text>" for a failed
# check. It exits 1 with one line and no change when this computer is no guest: hw.model
# must start with VirtualMac. It records no byte of Local State: the read goes to /dev/null.
#
# M1_BIN  The folder of the gate tools, for uidrive. The default is test/gate/bin of this
#         repository.

set -u

MODEL=$(/usr/sbin/sysctl -n hw.model 2> /dev/null)
case $MODEL in
  VirtualMac*) ;;
  *)
    printf 'k14_guest.sh: this computer is no guest (hw.model %s), and row K14 runs only in the guest: nothing changed\n' "${MODEL:-unknown}" >&2
    exit 1
    ;;
esac

MODE=${1:-}
case $MODE in
  --in-place | --clone) ;;
  *)
    printf 'usage: k14_guest.sh --in-place|--clone [<out folder>]\n' >&2
    exit 2
    ;;
esac

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)
BIN=${M1_BIN:-$ROOT/test/gate/bin}
OUT=${2:-$HOME/lba-gate-evidence/m5/k14-guest-$(date -u +%Y%m%dT%H%M%SZ)}
DATA="$HOME/Library/Application Support/Google/Chrome"
STATE="$DATA/Local State"
HOSTS="$DATA/NativeMessagingHosts"
FDA=kTCCServiceSystemPolicyAllFiles
TMP=/tmp/lba-k14
PASSWORD=${K14_PASSWORD:-admin}

emit() { printf 'K14 %s=%s\n' "$1" "$(printf '%s' "${2:-not measured: no value}" | tr '\n' ' ' | sed "s|$HOME|~|g")"; }

bad() { printf 'K14 FAIL %s\n' "$*"; }

die() {
  printf 'k14_guest.sh: %s\n' "$*" >&2
  exit 1
}

mkdir -p -- "$OUT" || die "no folder $OUT"
ui() { "$BIN/uidrive" "$@"; }

# === Part 1: the grants ===

# tcc_rows prints the Full Disk Access rows of one TCC database, read only.
tcc_rows() {
  local rows rc=0
  rows=$(/usr/bin/sqlite3 -readonly "$1" "select client || ' (client_type ' || client_type || ', auth_value ' || auth_value || ', auth_reason ' || auth_reason || ')' from access where service = '$FDA'" 2>&1) || rc=$?
  if [ "$rc" != 0 ]; then
    printf 'not read (exit %s): %s' "$rc" "$rows"
  else
    printf '%s\n' "${rows:-no row}" | awk '{ printf "%s%s", sep, $0; sep = " and " }'
  fi
}

emit macos "$(/usr/bin/sw_vers -productVersion)"
emit model "$MODEL"
emit tcc_user "$(tcc_rows "$HOME/Library/Application Support/com.apple.TCC/TCC.db")"
emit tcc_system "$(tcc_rows "/Library/Application Support/com.apple.TCC/TCC.db")"

# === The two commands ===

# The script that runs the two commands and prints their results on one line. Terminal
# runs the same file in parts 3 and 4. The limit of 20 s ends a command that waits on a
# prompt of macOS, with the exit code 142.
mkdir -p -- "$TMP" || die "no folder $TMP"
cat > "$TMP/cmds.sh" << 'EOF'
#!/bin/bash
state="$HOME/Library/Application Support/Google/Chrome/Local State"
hosts="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts"
limit() { /usr/bin/perl -e 'alarm shift; exec @ARGV or exit 127' 20 "$@"; }
rc=0
err=$(limit /bin/cat "$state" 2>&1 > /dev/null) || rc=$?
printf 'read of Local State: exit %s%s' "$rc" "${err:+, error: $err}"
rc=0
err=$(limit /usr/bin/touch "$hosts/k14.tmp" 2>&1) || rc=$?
printf ' / write in NativeMessagingHosts: exit %s%s' "$rc" "${err:+, error: $err}"
/bin/rm -f "$hosts/k14.tmp" 2> /dev/null
printf '\n'
EOF
chmod 755 "$TMP/cmds.sh"

# session_app prints the app that started the session of this script. macOS gives each
# process that an app starts the variable __CFBundleIdentifier with the bundle id of that
# app, and a child keeps it, also when its parent has ended. With no such variable (a run
# through tart exec has none), it prints the first process above this script whose program
# is in an application bundle, or the top process below launchd.
session_app() {
  local pid=$$ comm last=
  if [ -n "${__CFBundleIdentifier:-}" ]; then
    printf '%s' "$__CFBundleIdentifier"
    return 0
  fi
  while [ "${pid:-1}" -gt 1 ]; do
    comm=$(/bin/ps -o comm= -p "$pid" 2> /dev/null) || break
    last=$comm
    case $comm in
      *.app/Contents/MacOS/*)
        printf '%s' "$comm" | sed 's|.*/\([^/]*\)\.app/Contents/MacOS/.*|\1|'
        return 0
        ;;
    esac
    pid=$(/bin/ps -o ppid= -p "$pid" 2> /dev/null | tr -d ' ')
  done
  printf '%s' "${last:-unknown}"
}

# grants prints the count of the Full Disk Access rows with a grant whose client names $1.
grants() {
  /usr/bin/sqlite3 -readonly "/Library/Application Support/com.apple.TCC/TCC.db" \
    "select count(*) from access where service = '$FDA' and auth_value = 2 and client like '%' || '$1' || '%'" 2> /dev/null || printf 'an unknown count of'
}

# system_agents prints the pids of the agents that show the prompts of macOS. Only a
# window of one of them gets a press.
system_agents() {
  /usr/bin/pgrep -x UserNotificationCenter
  /usr/bin/pgrep -x CoreServicesUIAgent
  /usr/bin/pgrep -x SecurityAgent
}

# prompt_agents prints the pids whose new windows the row records: the front pid, and
# the system agents. The front pid can be any app of the person, so it is a record only.
prompt_agents() {
  ui front 2> /dev/null
  system_agents
}

snap() {
  local pid
  for pid in $(prompt_agents | sort -u); do
    ui windows "$pid" 2> /dev/null | grep 'onscreen=true' | sed -n "s/^id=\([0-9]*\) .*/$pid \1/p"
  done | sort -u
}

# prompts <tag> <before file> prints each new window of macOS with its texts and buttons,
# and presses the button of a prompt that gives no grant.
prompts() {
  local tag=$1 before=$2 pid id found= text
  snap > "$OUT/$tag-windows.txt"
  while read -r pid id; do
    [ -n "$pid" ] || continue
    grep -qxF -- "$pid $id" "$before" && continue
    ui list "$pid" > "$OUT/$tag-$pid.ax" 2> /dev/null || true
    ui shot "$pid" "$OUT/$tag-$pid-$id.png" "$id" > /dev/null 2>&1 || true
    text=$(grep -E 'role=AX(StaticText|Button) ' "$OUT/$tag-$pid.ax" | sed 's/ frame=.*//; s/^\[[0-9]*\] //; s/ depth=[0-9]*//' | cut -c1-300 | tr '\n' '/' | sed 's|/$||; s|/| / |g')
    found="$found window $id of $(/bin/ps -o comm= -p "$pid" | sed 's|.*/||'): ${text:-no text read}, image $tag-$pid-$id.png."
    # "Don't Allow" gives no grant. The name starts with Don, whatever the apostrophe.
    if system_agents | grep -qx -- "$pid"; then
      ui press "$pid" --role AXButton --name Don > /dev/null 2>&1 && found="$found Pressed the button that starts with Don."
    fi
  done < "$OUT/$tag-windows.txt"
  printf '%s' "${found:-no prompt}"
}

# here runs the two commands in the context of this script, and looks for a prompt.
here() {
  local tag=$1
  snap > "$OUT/$tag-before.txt"
  /bin/bash "$TMP/cmds.sh" > "$OUT/$tag.txt" 2>&1
  emit "$tag" "$(cat -- "$OUT/$tag.txt")"
  emit "${tag}_prompt" "$(prompts "$tag" "$OUT/$tag-before.txt")"
}

[ -e "$STATE" ] || emit note_local_state "no file Local State in the Chrome data folder of this account, so the read has no file to read"
[ -d "$HOSTS" ] || emit note_hosts "no folder NativeMessagingHosts in the Chrome data folder of this account, so the write has no folder"

if [ "$MODE" = --in-place ]; then
  emit context "the two commands ran in a shell of a session that $(session_app) started (TERM_PROGRAM ${TERM_PROGRAM:-not set}), and $(session_app) has $(grants "$(session_app)") Full Disk Access rows with a grant in the system database"
  here caller
  emit tart_exec "not measured: this run is no run through tart exec"
  emit terminal_nogrant "not measured as a new Terminal window: see caller, when the context names com.apple.Terminal"
  emit terminal_grant_same "not measured: the grant and the quit of Terminal need a clone of the guest image (--clone)"
  emit terminal_grant_new "not measured: the grant and the quit of Terminal need a clone of the guest image (--clone)"
  rm -f -- "$TMP/cmds.sh"
  rmdir "$TMP" 2> /dev/null || true
  exit 0
fi

# === Part 2: through tart exec ===

emit context "the script ran in a session of $(session_app), which has $(grants "$(session_app)") Full Disk Access rows with a grant in the system database"
here tart_exec

# === Part 3: Terminal with no grant ===

# term_pid prints the pid of Terminal.
term_pid() { /usr/bin/pgrep -x Terminal | head -n 1; }

# in_terminal <label> types one command line into the front window of Terminal, which
# runs the two commands and writes their line to a file below /tmp, and waits for it.
in_terminal() {
  local label=$1 pid n=0
  rm -f -- "$TMP/$label.txt"
  pid=$(term_pid)
  [ -n "$pid" ] || die "no Terminal process for $label"
  snap > "$OUT/$label-before.txt"
  ui activate "$pid" > /dev/null 2>&1 || true
  ui type "$pid" "/bin/bash $TMP/cmds.sh > $TMP/$label.tmp 2>&1; mv $TMP/$label.tmp $TMP/$label.txt" || die "uidrive type failed for $label"
  ui key "$pid" return || die "uidrive key return failed for $label"
  until [ -f "$TMP/$label.txt" ]; do
    [ "$n" -lt 60 ] || break
    n=$((n + 1))
    sleep 1
  done
  emit "$label" "$(cat -- "$TMP/$label.txt" 2> /dev/null || printf 'not measured: no result file in 60 s')"
  emit "${label}_prompt" "$(prompts "$label" "$OUT/$label-before.txt")"
}

# open_terminal starts Terminal, or opens a new window of it, and waits for the window.
open_terminal() {
  local n=0
  /usr/bin/open -a Terminal || die "open -a Terminal failed"
  until [ -n "$(term_pid)" ] && ui windows "$(term_pid)" 2> /dev/null | grep -q 'onscreen=true'; do
    [ "$n" -lt 30 ] || die "no Terminal window in 30 s"
    n=$((n + 1))
    sleep 1
  done
  sleep 2
}

/usr/bin/tccutil reset SystemPolicyAllFiles com.apple.Terminal > "$OUT/tccutil.txt" 2>&1 || true
emit reset "tccutil reset SystemPolicyAllFiles com.apple.Terminal: $(cat -- "$OUT/tccutil.txt")"
open_terminal
in_terminal terminal_nogrant

# === Part 4: the grant, the same window, and a new window after the end of Terminal ===

# The names of the controls of System Settings are from general knowledge, and no run
# checked them: the first run in a clone keeps the whole tree of each step in the out
# folder, and a step that finds no control ends the script with its name.
/usr/bin/open 'x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles' || die "no System Settings"
sleep 5
spid=$(/usr/bin/pgrep -x 'System Settings' | head -n 1)
[ -n "$spid" ] || die "no System Settings process"
ui list "$spid" > "$OUT/settings-before.ax" 2> /dev/null || true
ui activate "$spid" > /dev/null 2>&1 || true
ui click-on "$spid" --role AXCheckBox --name Terminal > "$OUT/settings-click.txt" 2>&1 ||
  ui click-on "$spid" --role AXSwitch --name Terminal >> "$OUT/settings-click.txt" 2>&1 ||
  die "no switch of Terminal in the Full Disk Access list: see settings-before.ax"
sleep 3
# The question for the password of the account is a window of SecurityAgent, or a sheet.
for pid in $(/usr/bin/pgrep -x SecurityAgent) "$spid"; do
  if ui list "$pid" --role AXSecureTextField > /dev/null 2>&1; then
    ui activate "$pid" > /dev/null 2>&1 || true
    ui type "$pid" "$PASSWORD" || die "uidrive type of the password failed"
    ui key "$pid" return || die "uidrive key return failed after the password"
    break
  fi
done
sleep 3
ui list "$spid" > "$OUT/settings-after.ax" 2> /dev/null || true
ui shot "$spid" "$OUT/settings-after.png" > /dev/null 2>&1 || true
# macOS can ask to end Terminal now. "Later" keeps the window for the next read.
ui press "$spid" --role AXButton --name Later > "$OUT/settings-later.txt" 2>&1 || true
emit grant "Full Disk Access rows after the clicks: $(tcc_rows "/Library/Application Support/com.apple.TCC/TCC.db") / the question of macOS after the switch: $(grep -c -i 'reopen' "$OUT/settings-after.ax" 2> /dev/null || printf 0) lines with Reopen"
# The count is of the rows of Terminal alone. A pattern on the text of all rows would
# also take the grant of a client that comes after Terminal in the list.
case $(grants com.apple.Terminal) in
  '' | 0 | *[!0-9]*) bad "part 4: the clicks gave Terminal no Full Disk Access row with a grant" ;;
esac

in_terminal terminal_grant_same

# The end of Terminal, and a new window.
pid=$(term_pid)
ui activate "$pid" > /dev/null 2>&1 || true
ui key "$pid" cmd+q || die "uidrive key cmd+q failed for Terminal"
sleep 2
ui press "$pid" --role AXButton --name Terminate > /dev/null 2>&1 || true
n=0
while [ -n "$(term_pid)" ] && [ "$n" -lt 20 ]; do
  n=$((n + 1))
  sleep 1
done
[ -z "$(term_pid)" ] || die "Terminal did not end"
open_terminal
in_terminal terminal_grant_new
exit 0
