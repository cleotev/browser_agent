#!/bin/bash
# The one stub of the tests of m1_chrome.sh. The test copies it as scratch, uidrive,
# lba, probe, server, and ps, and it picks its part by that name. Each call adds a
# line to $M1STUB_DIR/log. $M1STUB_MODE selects one failure. Each pid is above the
# highest pid of macOS, so no process has it. A stub sends no signal. The modes named
# ui-* act on the presses of row UC8 only, so one row fails and row T1 stays good.
set -eu

dir=$M1STUB_DIR
mode=${M1STUB_MODE:-}

log() { printf '%s\n' "$*" >> "$dir/log"; }

# next adds 1 to a counter file and prints it.
next() {
  local n=0
  [ ! -e "$dir/$1" ] || n=$(cat "$dir/$1")
  echo $((n + 1)) | tee "$dir/$1"
}

case ${0##*/} in
  scratch)
    log "scratch $* @${LBA_TEST_CHROME_HOME:-}"
    case $1 in
      prepare)
        home=$dir/gate/home root=$dir/gate/root
        [ "$mode" != pin-outside ] || home=$dir/elsewhere/home
        [ "${2:-}" != --home ] || { home=$3; root=$5; }
        mkdir -p "$home/gate" "$root" "$dir/gate/out"
        [ "$mode" = no-marker ] || : > "$home/gate/home-marker"
        printf "export LBA_TEST_CHROME_HOME='%s'\nexport LBA_TEST_ROOT='%s'\nexport LBA_GATE_OUT='%s'\n" \
          "$home" "$root" "$dir/gate/out"
        ;;
      setup)
        if [ "$mode" = other-id ] && [ "${3##*/}" = ext-b ]; then echo bbbb; else echo aaaa; fi
        if [ "$mode" != no-prefs ]; then
          prefs="$LBA_TEST_CHROME_HOME/Library/Application Support/Google/Chrome/Default"
          mkdir -p "$prefs"
          echo '{}' > "$prefs/Preferences"
          [ "$mode" != bad-prefs ] || echo x > "$prefs/Preferences"
        fi
        ;;
      start | adopt)
        pid=$((1000000 + $(next pids)))
        [ "$mode $1" != "bad-adopt adopt" ] || pid=12abc
        log "printed $pid"
        echo "$pid"
        ;;
    esac
    ;;
  uidrive)
    log "uidrive $*"
    case $1 in
      press)
        case $* in *cc1-ui:*) : > "$dir/uc8-press" ;; esac
        if [ -e "$dir/uc8-press" ]; then
          case $mode in
            ui-many) exit 5 ;;
            ui-none) exit 4 ;;
            ui-focus) exit 3 ;;
          esac
        fi
        n=$(next press)
        [ "$mode" != focus ] || exit 3
        [ "$mode" != five-twice ] || exit 5
        [ "$n" != 1 ] || exit 5 # Then list and --index 0 follow.
        [ "$n" != 3 ] || exit 4 # Then a retry follows.
        case $* in
          *Confirm*)
            file=$LBA_TEST_ROOT/state/pairing.json
            record='{"browser_id":"b","label":"Home","profile_directory":"Default"}'
            [ ! -e "$file" ] || record="$record,$record"
            mkdir -p "${file%/*}"
            echo "[$record]" > "$file"
            chmod 600 "$file"
            ;;
        esac
        ;;
      list)
        # The prompt opens late, so the first look in a real run finds no button.
        case $* in *Decline*) [ "$(next decline-list)" != 1 ] || exit 4 ;; esac
        echo '[0] role=AXButton depth=9'
        [ ! -e "$dir/canned/ax" ] || cat "$dir/canned/ax"
        ;;
      read)
        [ "$mode" != no-tooltip ] || exit 4
        path="$(cd "$M1_BIN" && pwd -P)/probe"
        [ "$mode" != other-tooltip ] || path=/bin/other
        echo "role=AXPopUpButton depth=5 AXHelp=\"cc1-ui: $path\""
        ;;
      shot)
        : > "$3"
        case "$mode ${3##*/}" in 'empty-shot uc8-'*) ;; *) echo x > "$3" ;; esac
        ;;
    esac
    ;;
  lba)
    log "lba $*"
    folder="$LBA_TEST_CHROME_HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts"
    mkdir -p "$folder"
    echo '{"name":"lba.host","allowed_origins":["chrome-extension://aaaa/"]}' > "$folder/lba.host.json"
    ;;
  probe)
    log "probe $*"
    list=${2##*/}
    list=${list%.json}
    case $list in
      uc19-*) # The socket comes first, because the script reads it after the reply.
        mkdir -p "$LBA_TEST_ROOT/state/sock"
        : > "$LBA_TEST_ROOT/state/sock/$list.sock"
        [ "$mode" != three-socks ] || : > "$LBA_TEST_ROOT/state/sock/extra.sock"
        ;;
    esac
    cat "$dir/canned/$list.lines"
    case "$mode $list" in
      'hold uc19-'*)
        log "background pid $$"
        exec /bin/sleep 30 # A failed step must stop both by pid.
        ;;
    esac
    if [ "$mode" = ps-flag ]; then # A failed step must stop this by pid.
      log "background pid $$"
      exec /bin/sleep 30
    fi
    ;;
  server)
    log "background pid $$"
    echo 'listening on http://127.0.0.1:43210' >&2
    exec /bin/sleep 30 # The script must stop this by pid.
    ;;
  ps)
    log "ps $*"
    line='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --profile-directory=Default'
    [ "$mode" != ps-flag ] || line="$line --enable-automation"
    echo "$line"
    ;;
esac
