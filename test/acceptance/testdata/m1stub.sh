#!/bin/bash
# The one stub of the tests of m1_chrome.sh, test/investigate/run.sh,
# test/investigate/m2/run.sh, the chain scripts in test/acceptance/m2, and the M2.1 gate
# scripts m2_chrome.sh and m2_lifecycle.sh. The test copies it as scratch, uidrive, lba, probe,
# server, and ps, for run.sh also as pgrep, sqlite3, and investigate, and for the gate
# scripts also as go, which prints canned/go.txt. It picks its part by that name. Each call adds a line to $M1STUB_DIR/log. $M1STUB_MODE selects one
# failure. Each pid is above the highest pid of macOS, so no process has it. A stub sends
# no signal. The modes named ui-* act on the presses of row UC8 only, so one row fails
# and row T1 stays good. A file under canned/ gives a canned answer: the probe lines of
# a list, the rows of uidrive list, the rows of an open toolbar menu (menu), the answers
# of scratch debug and investigate, the pairing file that a click-on of Save writes
# (save-pairing.json), and each request that a real Chrome sends, which becomes a line of
# server.log when the call that causes it runs. A list can also have <list>.requests for
# server.log and <list>.audit for the audit log of the daemon. The file locked in
# $M1STUB_DIR makes uidrive check read a locked screen, with any mode.
# setup writes the Preferences of the profile that --profile names, by default Default.
# As gaterun, it prints the lines of the verb seed for its flags, as a seed that answered
# each prompt, and calls no other tool. The mode seed-fail makes it print FAIL seed and
# exit 1.
set -eu

dir=$M1STUB_DIR
mode=${M1STUB_MODE:-}
pairing_file=${LBA_TEST_ROOT:-}/state/pairing.json # Set once scratch prepare has run.

log() { printf '%s\n' "$*" >> "$dir/log"; }

# save_pairing writes stdin as the pairing file with mode 600, as the daemon does when a
# client saves a record.
save_pairing() {
  mkdir -p "${pairing_file%/*}"
  cat > "$pairing_file"
  chmod 600 "$pairing_file"
}

# next adds 1 to a counter file and prints it.
next() {
  local n=0
  [ ! -e "$dir/$1" ] || n=$(cat "$dir/$1")
  echo $((n + 1)) | tee "$dir/$1"
}

# uc8_rows prints a read of the whole window once the panel of UC8 has moved. As in a
# real run, the first read after the close still shows the panel, and the second has
# the panel gone and other frames. The row of the call after the close needs that call
# to have started.
uc8_rows() {
  local read
  case $(cat "$dir/uc8-toggle") in
    2)
      read=$(next uc8-close-read)
      if [ "$read" = 1 ] || [ "$mode" = panel-stays ]; then
        cat "$dir/canned/ax"
        return
      fi
      grep -v -e 'Close Side Panel' -e 'AXValue="page_text"' "$dir/canned/ax" || true
      [ "$read" != 2 ] || echo '[8] role=AXGroup depth=7 frame=1,1,1,1'
      ;;
    3)
      cat "$dir/canned/ax"
      # A panel that stayed open closes on this press, so it shows no row.
      if [ "$mode" != no-later-row ] && [ "$mode" != panel-stays ] && [ -e "$LBA_GATE_OUT/uc8.go" ]; then
        echo '[9] role=AXStaticText depth=20 AXValue="page_text"'
      fi
      ;;
    *) cat "$dir/canned/ax" ;;
  esac
}

# request adds the canned lines of $1 to the log of the test server.
request() {
  [ ! -e "$dir/canned/$1" ] || cat "$dir/canned/$1" >> "$LBA_GATE_OUT/server.log"
}

# menu_rows prints the items of canned/menu with the name of the select in the call $1.
# A name matches as in uidrive: in any case and in any part of the text. With no row it
# prints the error of uidrive and returns 4.
menu_rows() {
  local name=${1##*--name }
  name=${name%% --*}
  grep -F 'role=AXMenuItem ' "$dir/canned/menu" | grep -iF -- "$name" && return 0
  echo "uidrive: no match in $(grep -c '^\[' "$dir/canned/menu") nodes" >&2
  return 4
}

case ${0##*/} in
  scratch)
    log "scratch $* @${LBA_TEST_CHROME_HOME:-}"
    case $1 in
      prepare)
        [ "$mode" != prepare-fail ] || exit 1
        home=$dir/gate/home root=$dir/gate/root
        [ "$mode" != pin-outside ] || home=$dir/elsewhere/home
        [ "${2:-}" != --home ] || { home=$3; root=$5; }
        mkdir -p "$home/gate" "$root" "$dir/gate/out"
        [ "$mode" = no-marker ] || : > "$home/gate/home-marker"
        printf "export LBA_TEST_CHROME_HOME='%s'\nexport LBA_TEST_ROOT='%s'\nexport LBA_GATE_OUT='%s'\n" \
          "$home" "$root" "$dir/gate/out"
        ;;
      setup)
        [ "$mode" != setup-fail ] || exit 1
        case "$mode ${3##*/}" in
          'other-id ext-b') echo bbbb ;;
          *' keystub') echo kkkk ;; # The key stub of UC40 has its own key.
          *) echo aaaa ;;
        esac
        if [ "$mode" != no-prefs ]; then
          profile=Default
          [ "${4:-}" != --profile ] || profile=$5
          prefs="$LBA_TEST_CHROME_HOME/Library/Application Support/Google/Chrome/$profile"
          mkdir -p "$prefs"
          echo '{}' > "$prefs/Preferences"
          [ "$mode" != bad-prefs ] || echo x > "$prefs/Preferences"
        fi
        ;;
      start | adopt | pid)
        pid=$((1000000 + $(next pids)))
        [ "$mode $1" != "bad-adopt adopt" ] || pid=12abc
        log "printed $pid"
        echo "$pid"
        ;;
      stop)
        rm -f "$dir/second-ran" "$dir/typed-landed" "$dir/typed-text"
        ;;
      debug) # debug --timeout <t> --profile <p> <prelude> <snippet>
        name=${7##*/}
        name=${name%.js}
        [ "$mode" != "debug-silent-$name" ] || { echo 'no target' >&2; exit 1; }
        printf '{"file":"%s","value":true,"exception":null}\n' "$6"
        case $mode in
          "debug-throw-$name")
            printf '{"file":"%s","value":null,"exception":"Error: boom"}\n' "$7"
            exit 1
            ;;
          "debug-false-$name")
            printf '{"file":"%s","value":{"ok":false,"error":"the snippet passed 50000 ms","log":["so far"]},"exception":null}\n' "$7"
            exit 0
            ;;
        esac
        case $name in
          navigate-method)
            request via-page-navigate
            request via-tabs-update
            ;;
          bar-height) request bar-height ;;
          *) request "debug/$name.requests" ;; # Any other snippet, such as one of test/investigate/m2.
        esac
        /usr/bin/jq -c -n --arg f "$7" --slurpfile v "$dir/canned/debug/$name.json" '{file: $f, value: $v[0], exception: null}'
        ;;
      second)
        stayed=false
        case $mode in
          second-refused)
            echo 'scratch: pid 1 holds the scratch lock, and no record names it' >&2
            exit 1
            ;;
          second-stayed) stayed=true ;;
        esac
        : > "$dir/second-ran"
        printf '{"exit_code":0,"signal":"","output":"Opening in existing browser session.\\n","ms":5,"stayed":%s,"lock_kept":true}\n' "$stayed"
        ;;
    esac
    ;;
  uidrive)
    log "uidrive $*"
    # A canned toolbar menu (canned/menu) is open. AXShowMenu opens it, a full list gives
    # its rows, and a select or a press of an item needs a row with its name. These calls
    # skip the modes and the press counters below.
    if [ -e "$dir/canned/menu" ]; then
      case $* in
        'press '*'--action AXShowMenu'*) exit 0 ;;
        'press '*'--role AXMenuItem --name '*)
          menu_rows "$*" > /dev/null
          exit
          ;;
        'list '*'--role AXMenuItem --name '*)
          menu_rows "$*"
          exit
          ;;
      esac
      if [ "$1 $#" = "list 2" ]; then
        cat "$dir/canned/menu"
        exit 0
      fi
    fi
    case $1 in
      check) # The file locked stands for a locked screen.
        if [ -e "$dir/locked" ]; then echo screen_locked=true; else echo screen_locked=false; fi
        ;;
      press | click-on)
        case "$mode $*" in 'quit-fail '*Quit*) exit 1 ;; esac
        case $* in *Cancel*) : > "$dir/cancel-pressed" ;; esac
        case $* in *cc1-ui:*) : > "$dir/uc8-press" ;; esac
        # The click of the site prompt of UC16 comes after UC8, and it is none of its presses.
        of_uc8=1
        case $* in *'Always allow'*) of_uc8=0 ;; esac
        if [ -e "$dir/uc8-press" ] && [ "$of_uc8" = 1 ]; then
          case $mode in
            ui-many) exit 5 ;;
            ui-none) exit 4 ;;
            ui-focus) exit 3 ;;
          esac
        fi
        case "$mode $*" in 'focus-index'*'--index 0'*) exit 3 ;; esac
        n=$(next press)
        [ "$mode" != focus ] || exit 3
        [ "$mode" != five-twice ] || exit 5
        [ "$n" != 1 ] || exit 5 # Then list and --index 0 follow.
        [ "$n" != 3 ] || exit 4 # Then a retry follows.
        case $* in
          *cc1-ui:*)
            [ "$(next uc8-toggle)" != 3 ] || [ -e "$LBA_GATE_OUT/uc8.go" ] || log 'opened again before the call'
            ;;
        esac
        # Only a click-on writes a record. As in a real run, a press of a button of the
        # page fires no event there, so it changes nothing (issue 58). Save writes nothing
        # with no canned file, as when no client saved the pick.
        case $* in
          click-on*Confirm*)
            record='{"browser_id":"b","label":"Home","profile_directory":"Default"}'
            [ ! -e "$pairing_file" ] || record="$record,$record"
            echo "[$record]" | save_pairing
            ;;
          click-on*Save*)
            [ ! -e "$dir/canned/save-pairing.json" ] || save_pairing < "$dir/canned/save-pairing.json"
            ;;
        esac
        ;;
      list)
        # A dark tree, as when the screen locked on G3 of 2026-11-07: the application
        # and its menu bar. A full list gives one row, and a select finds no match. The mode
        # is for the reads of the rows, so the look of cc2_click for a prompt button still
        # finds it, as the click-on of that button does here.
        if [ "$mode" = dark ]; then
          case $* in
            *'--name Confirm' | *'--name Decline' | *'--name Always allow') ;;
            *)
              [ "$#" = 2 ] || { echo 'uidrive: no match in 2 nodes' >&2; exit 4; }
              echo '[0] role=AXApplication depth=0 AXTitle="Chrome"'
              exit 0
              ;;
          esac
        fi
        # The prompt opens late, so the first look in a real run finds no button.
        case $* in *Decline*) [ "$(next decline-list)" != 1 ] || exit 4 ;; esac
        case "$mode $*" in 'no-cancel '*Cancel*) exit 1 ;; esac
        [ "$mode" != typed-list-fail ] || [ ! -e "$dir/typed-text" ] || exit 1
        echo '[0] role=AXButton depth=9'
        if [ -e "$dir/cancel-pressed" ]; then # The bar ends with a press of Cancel.
          grep -v debugging "$dir/canned/ax" || true
        elif [ "$#" = 2 ] && [ -e "$dir/uc8-toggle" ]; then
          uc8_rows
        elif [ -e "$dir/canned/ax" ]; then
          cat "$dir/canned/ax"
        fi
        # As in a real run, the address bar has no scheme, and the keys of a mode can land
        # in another Chrome or stop short of the return key.
        if [ -e "$dir/typed-text" ] && [ "$mode" != typed-elsewhere ]; then
          typed=$(cat "$dir/typed-text")
          echo "[90] role=AXTextField depth=9 AXTitle=\"Address and search bar\" AXValue=\"${typed#http://}\""
        fi
        [ ! -e "$dir/typed-landed" ] || echo '[91] role=AXWebArea depth=9 AXTitle="LBA text"'
        ;;
      activate) # The wait of activate ends at its limit, or the AX call fails (#113).
        case $mode in
          front-never | activate-limit | focus-index-limit) exit 3 ;;
          activate-error | focus-index-error) exit 1 ;;
        esac
        ;;
      key)
        [ "$mode" != front-never ] || exit 3
        if [ "$3" = return ]; then
          request via-typed
          [ "$mode" = typed-no-return ] || : > "$dir/typed-landed"
        fi
        ;;
      type)
        [ "$mode" != type-focus ] || exit 3
        printf '%s' "$3" > "$dir/typed-text"
        ;;
      windows)
        [ "$mode" != no-windows ] || exit 1
        echo 'id=7 x=0 y=0 w=800 h=600 scale=2 layer=0 onscreen=true'
        echo 'id=8 x=0 y=0 w=1 h=1 scale=2 layer=0 onscreen=false'
        echo 'id=9 x=0 y=0 w=90 h=20 scale=2 layer=3 onscreen=true'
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
    case $list in
      bar) request bar ;;
      nav-proof) request via-page-navigate-proof ;;
    esac
    request "$list.requests"
    if [ -e "$dir/canned/$list.audit" ]; then
      mkdir -p "$LBA_TEST_ROOT/state"
      cat "$dir/canned/$list.audit" >> "$LBA_TEST_ROOT/state/audit.jsonl"
    fi
    [ "$mode" != "probe-exit-$list" ] || exit 7
    cat "$dir/canned/$list.lines"
    case "$mode $list" in
      'hold uc19-'* | 'ps-flag '*)
        log "background pid $$"
        exec /bin/sleep 30 # A failed step must stop this by pid.
        ;;
      'probe-exit t19' | 'probe-exit uc19-a') exit 7 ;;
    esac
    ;;
  server)
    log "background pid $$"
    echo 'listening on http://127.0.0.1:43210' >&2
    exec /bin/sleep 30 # The script must stop this by pid.
    ;;
  ps)
    log "ps $*"
    if [ "$1" = -o ]; then # ps -o comm= -p <pid>
      if [ "$mode" = other-child ]; then echo /bin/other; else echo "$M1_BIN/lba"; fi
      exit 0
    fi
    line='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome --profile-directory=Default'
    [ "$mode" != ps-flag ] || line="$line --enable-automation"
    echo "$line"
    ;;
  pgrep)
    log "pgrep $*"
    [ "$mode" != no-children ] || exit 1
    echo 2000001
    [ ! -e "$dir/second-ran" ] || echo 2000002
    ;;
  sqlite3)
    log "sqlite3 $*"
    [ "$mode" != no-history ] || { echo 'Error: in prepare, database is locked (5)' >&2; exit 1; }
    [ "$mode" != empty-history ] || exit 0
    echo 1
    ;;
  investigate)
    log "investigate $*"
    [ "$mode" != "$1-fail" ] || { echo "investigate $1: it failed" >&2; exit 1; }
    cat "$dir/canned/$1.txt"
    ;;
  go)
    log "go $*"
    cat "$dir/canned/go.txt"
    ;;
  gaterun) # gaterun seed --bin <dir> --port <n> [--pid <pid>] [--profile <name>] [--site <url>]...
    log "gaterun $*"
    if [ "$mode" = seed-fail ]; then
      echo 'FAIL seed: the stub fails'
      exit 1
    fi
    port= pid= sites=
    while [ "$#" -gt 0 ]; do
      case $1 in
        --port) port=$2 ;;
        --pid) pid=$2 ;;
        --site)
          host=${2#*://}
          sites="$sites ${host%%/*}"
          ;;
      esac
      shift
    done
    echo 'PASS gate binaries'
    if [ -n "$pid" ]; then echo "NOTE seed: uses Chrome $pid"; else echo 'NOTE seed: started scratch Chrome 1999999'; fi
    for host in 127.0.0.1 localhost '[::1]'; do echo "SEED $host:$port answered"; done
    for host in $sites; do echo "SEED $host answered"; done
    [ -n "$pid" ] || echo 'NOTE seed: stopped scratch Chrome 1999999'
    ;;
esac
