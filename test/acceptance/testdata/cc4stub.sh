#!/bin/bash
# The stub of the CC4 stub runs (m2_cc4_test.go). The test copies it as scratch, uidrive,
# and probe, and m1stub.sh as m1/scratch, m1/uidrive, and m1/probe in $M1STUB_DIR. It
# models the kill switch, which m1stub.sh cannot do: the stop state, the menu and the
# panel of the toolbar button, the tree of the window, and the clients of cc4.sh, whose
# answers read the stop state when they come. Each other call goes to m1stub.sh, which
# logs it. A call that this stub models adds its own line to $M1STUB_DIR/log.
# $M1STUB_MODE selects one case, and m1stub.sh has none of these names:
#   cc4-met-false    the wait_for of cc4-bravo ends with met: false, the broken case
#   cc4-attach       the read_page before Resume returns items, the other broken case
#   cc4-varseed      the home has a variations seed before the steps, so the start of
#                    Profile 2 applies it and nothing holds the debugger bar back
#   cc4-press-late   the first drag of UC34 releases at its end point before the Stop
#   cc4-press-stays  no release reaches buttons.html after the Stop
#   cc4-resume-never the Resume in the panel on Default (the last part of CC4-seed) never
#                    takes effect
# Each Resume takes effect only after two browser_status reads: the first gets no_browser
# (a case of this stub), and the second still reads stopped, as G2 saw a call right after
# the press still get stopped. The state files in $M1STUB_DIR: cc4-stopped (the agent is
# stopped, which browser_status of the probe cc4-stop reads), cc4-resuming (a Resume that
# has not taken effect yet, with the answer of the next read), cc4-menu (the menu of the
# toolbar button is open), cc4-panel (the side panel is open), cc4-noseed (the Chrome runs
# Profile 2), cc4-varseed (the home has a variations seed: a normal start of this home
# ran, or the mode cc4-varseed set it at prepare), cc4-applied (this Chrome applies the
# variations seed, so the bar of the session restore does not show; spec 12.1, Chrome
# 158), and live-<client> (the client has a tab). The flagged setups fetch no variations
# seed (spec 12.1). scratch stop ends them all but cc4-varseed and the live files, as a
# new Chrome would. A stub sends no signal. The tree has the form of Chrome 158 (G2,
# 2026-11-20): the profile name in the title of each window. A tool call while stopped
# returns stopped, as the extension does.
set -eu

dir=$M1STUB_DIR
mode=${M1STUB_MODE:-}

log() { printf '%s\n' "$*" >> "$dir/log"; }

# miss is a no match, with the text of the real tool.
miss() {
  echo 'uidrive: no match in 150 nodes' >&2
  exit 4
}

stopped() { [ -e "$dir/cc4-stopped" ]; }

# profile prints the name that Chrome adds to the title of a window.
profile() { if [ -e "$dir/cc4-noseed" ]; then echo 'Person 2'; else echo 'Your Chrome'; fi; }

# resume <menu|panel> is the press of a Resume control. The worker clears the stop state
# after the press returns, so the clear waits for the next two browser_status reads.
resume() {
  case "$mode:$1" in
    cc4-resume-never:panel) [ -e "$dir/cc4-noseed" ] || return 0 ;;
  esac
  echo error > "$dir/cc4-resuming"
}

end_line() { printf '{"kind":"end","steps":%s,"answered":%s,"missing":0,"exit_code":0}\n' "$1" "$1"; }

# stop_status prints the probe lines of a browser_status that reads the stop state, and
# moves a waiting Resume on by one read.
stop_status() {
  local text='{"events":[],"result":{}}' late=
  ! stopped || text='{"events":[],"result":{"stopped":true}}'
  [ ! -e "$dir/cc4-resuming" ] || late=$(cat "$dir/cc4-resuming")
  case $late in
    error)
      text='{"events":[],"code":"no_browser","message":"No browser is connected.","source":"builtin"}'
      echo stopped > "$dir/cc4-resuming"
      ;;
    stopped) rm -f "$dir/cc4-resuming" "$dir/cc4-stopped" ;;
  esac
  step_line 1 browser_status "$text"
  end_line 1
}

# toolbar <select...> is true when the select finds the toolbar button: its AX name lists
# the clients with a tab, or names the extension when no client has one (badge.ts).
toolbar() {
  case "$*" in
    *'--contains cc4-alpha:'*) [ -e "$dir/live-cc4-alpha" ] ;;
    *'--contains cc4-press:'*) [ -e "$dir/live-cc4-press" ] ;;
    *'--contains :'*) exit 2 ;; # An empty client name is a fault of the script.
    *'--name Local Browser Agent'*) ! ls "$dir"/live-* > /dev/null 2>&1 ;;
    *) return 1 ;;
  esac
}

# tree prints a whole read of the window: the debugger bar while an agent call is
# attached, the side panel when it is open, and the window of the bind prompt. On Profile
# 2 the bar of the session restore holds the debugger bar back, unless this Chrome
# applies the variations seed.
tree() {
  echo '[0] role=AXApplication depth=0 AXTitle="Google Chrome"'
  echo "[1] role=AXWindow depth=1 AXTitle=\"New Tab - Google Chrome - $(profile)\""
  echo '[2] role=AXPopUpButton depth=5 AXTitle="cc4-alpha: /gate/bin/probe" frame=900,60,28,28'
  if ! stopped && { [ ! -e "$dir/cc4-noseed" ] || [ -e "$dir/cc4-applied" ]; }; then
    echo '[3] role=AXButton depth=9 AXTitle="Cancel" frame=1178,153,60,24'
  fi
  [ ! -e "$dir/cc4-panel" ] || echo '[4] role=AXButton depth=8 AXDescription="Close Side Panel"'
  echo "[5] role=AXWindow depth=1 AXTitle=\"LBA - $(profile)\""
  echo '[6] role=AXWebArea depth=9 AXTitle="LBA"'
  echo '[7] role=AXButton depth=11 AXTitle="Confirm" frame=600,400,80,30'
}

# ui models the presses and reads of cc4.sh. The pid follows the verb.
ui() {
  local verb=$1 args
  shift 2
  args="$*"
  case "$verb $args" in
    'press --role AXPopUpButton '*)
      toolbar "$args" || miss
      case $args in
        *'--action AXShowMenu'*)
          : > "$dir/cc4-menu"
          echo 'uidrive: AXShowMenu failed: AXError -25204' >&2 # As on G3: the menu opens all the same.
          exit 1
          ;;
      esac
      if [ -e "$dir/cc4-panel" ]; then rm -f "$dir/cc4-panel"; else : > "$dir/cc4-panel"; fi
      echo 'AXPress role=AXPopUpButton depth=5'
      ;;
    'press --role AXMenuItem --name Stop agent' | 'press --role AXMenuItem --name Resume agent')
      [ -e "$dir/cc4-menu" ] || miss
      rm -f "$dir/cc4-menu"
      case $args in *Stop*) : > "$dir/cc4-stopped" ;; *) resume menu ;; esac
      echo "AXPress role=AXMenuItem depth=3 AXTitle=\"${args#*--name }\""
      ;;
    'list --role AXButton --name Stop agent' | 'click-on --role AXButton --name Stop agent')
      [ -e "$dir/cc4-panel" ] && ! stopped || miss
      [ "$verb" = list ] || : > "$dir/cc4-stopped"
      echo '[0] role=AXButton depth=12 AXTitle="Stop agent" frame=1300,200,200,40'
      ;;
    'list --role AXButton --name Resume agent' | 'click-on --role AXButton --name Resume agent')
      [ -e "$dir/cc4-panel" ] && stopped || miss
      if [ "$verb" = list ]; then # The look of cc2_click before its click.
        echo '[0] role=AXButton depth=12 AXTitle="Resume agent" frame=1300,200,200,40'
        exit 0
      fi
      resume panel
      echo 'click-on role=AXButton depth=12 AXTitle="Resume agent"'
      ;;
    'key ctrl+shift+s') : > "$dir/cc4-stopped" ;;
    *) miss ;;
  esac
}

# The probe lines, in the shape of test/probe.
step_line() {
  /usr/bin/jq -c -n --argjson s "$1" --arg n "$2" --arg t "$3" \
    '{step: $s, kind: "call", name: $n, id: ($s + 1), status: "result", is_error: ($t | test("\"code\"")), text: $t}'
}

wait_line() { /usr/bin/jq -c -n --argjson s "$1" --arg f "$2" --arg st "$3" '{step: $s, kind: "wait", name: $f, status: $st, detail: $f}'; }

# until_file <file> waits up to 30 s for a file.
until_file() {
  local n=0
  until [ -e "$1" ]; do
    [ "$n" -lt 1500 ] || exit 1
    n=$((n + 1))
    /bin/sleep 0.02
  done
}

# now prints the ts of an audit line, the clock of cc4verdict --now in seconds.
now() {
  local ms
  ms=$("$dir/cc4verdict" --now)
  printf '%s.%03d' "$((ms / 1000))" "$((ms % 1000))"
}

audit() { printf '%s\n' "$1" >> "$LBA_TEST_ROOT/state/audit.jsonl"; }

# report adds one report of buttons.html to the log of the test server.
report() {
  printf '{"time":"2026-11-17T10:00:10Z","method":"GET","host":"127.0.0.1:43210","path":"/204?page=buttons&ev=%s&id=pad&trusted=true&button=0&buttons=%s&x=%s&y=%s&n=%s","sec_fetch_user":null,"sec_fetch_site":"same-origin","referer":null}\n' \
    "$@" >> "$LBA_GATE_OUT/server.log"
}

blocked='{"events":[],"code":"stopped","message":"The user stopped the agent.","fix":"The user stopped the agent. Wait until the user resumes it in the side panel.","source":"builtin"}'

# client runs the list of a client of cc4.sh. A wait_for holds until the agent stops, and
# each other answer reads the stop state when it comes.
client() {
  local name=$1 who tab=12 step=0 kind save id page items ms code block late
  case $name in
    *-a) who=cc4-alpha ;;
    *-b) who=cc4-bravo tab=13 ;;
    *) who=cc4-press ;;
  esac
  # A client that cc4.sh stops by its pid has no tab after it, as its daemon is gone.
  trap 'rm -f -- "$dir/live-$who"; exit 143' TERM
  id="$name-$$"
  page="{\"untrusted\":true,\"url\":\"http://127.0.0.1:43210/m2/buttons.html\",\"title\":\"LBA buttons\""
  items="{\"events\":[],\"tab_id\":$tab,\"page\":$page,\"items\":[{\"ref\":\"e1\",\"role\":\"button\",\"name\":\"Hold me\"}]},\"result\":{\"generation\":1}}"
  /usr/bin/jq -r '.[] | if has("wait_file") then "wait \(.wait_file)" else "\(.call) \(.save // "-")" end' "$2" > "$dir/$name.steps"
  while read -r kind save; do
    step=$((step + 1))
    case $kind in
      wait)
        wait_line "$step" "$save" waiting
        until_file "$save"
        wait_line "$step" "$save" resumed
        ;;
      tab_open)
        if stopped; then
          step_line "$step" tab_open "$blocked"
        else
          : > "$dir/live-$who"
          step_line "$step" tab_open "{\"events\":[],\"tab_id\":$tab,\"page\":$page},\"result\":{}}"
        fi
        ;;
      wait_for)
        audit "{\"event\":\"start\",\"ts\":$(now),\"id\":\"$id\",\"client\":\"$who\",\"client_path\":\"/gate/bin/probe\",\"tool\":\"wait_for\",\"url\":\"\",\"args\":{\"tab_id\":$tab,\"until\":\"text\",\"value\":\"LBA-NEVER\"}}"
        until_file "$dir/cc4-stopped"
        ms=3000 code=stopped block=$blocked
        if [ "$mode:$who" = cc4-met-false:cc4-bravo ]; then
          ms=20000 code=ok block="{\"events\":[],\"tab_id\":$tab,\"page\":$page},\"result\":{\"met\":false,\"waited_ms\":20000,\"generation\":1}}"
        fi
        audit "{\"event\":\"end\",\"ts\":$(now),\"id\":\"$id\",\"client\":\"$who\",\"client_path\":\"/gate/bin/probe\",\"tool\":\"wait_for\",\"url\":\"\",\"ms\":$ms,\"code\":\"$code\",\"method\":\"\",\"masked\":false,\"cdp\":[]}"
        step_line "$step" wait_for "$block"
        ;;
      read_page)
        if stopped && { [ "$save" = resumed ] || [ "$mode" != cc4-attach ]; }; then
          step_line "$step" read_page "$blocked"
        else
          step_line "$step" read_page "$items"
        fi
        ;;
      act) # The drag of UC34: the path, the press, one move, then the release of the Stop.
        report pointermove 0 60 60 2
        report mousedown 1 60 60 3
        report pointermove 1 88 78 4
        late=0
        [ "$mode:$name" != cc4-press-late:cc4-press-1 ] || late=1
        if [ "$late" = 1 ]; then
          report pointermove 1 340 240 5
          report mouseup 0 340 240 6
        fi
        until_file "$dir/cc4-stopped"
        if [ "$late" = 0 ] && [ "$mode" != cc4-press-stays ]; then
          report mouseup 0 88 78 5
        fi
        step_line "$step" act "$blocked"
        ;;
    esac
  done < "$dir/$name.steps"
  rm -f "$dir/live-$who"
  end_line "$step"
}

case ${0##*/} in
  scratch)
    case $1 in
      prepare)
        rm -f "$dir/cc4-varseed" # A real prepare makes a clean home.
        [ "$mode" != cc4-varseed ] || : > "$dir/cc4-varseed"
        ;;
      start)
        # The first normal start of the home fetches the variations seed, and each later
        # start applies it.
        [ ! -e "$dir/cc4-varseed" ] || : > "$dir/cc4-applied"
        : > "$dir/cc4-varseed"
        [ "${3:-}" != 'Profile 2' ] || : > "$dir/cc4-noseed"
        ;;
      stop) rm -f "$dir/cc4-stopped" "$dir/cc4-resuming" "$dir/cc4-menu" "$dir/cc4-panel" "$dir/cc4-noseed" "$dir/cc4-applied" ;;
    esac
    exec "$dir/m1/scratch" "$@"
    ;;
  uidrive)
    case "$1 $#" in
      'list 2')
        log "uidrive $*"
        tree
        exit 0
        ;;
      'press '* | 'key '* | 'list '* | 'click-on '*) ;;
      *) exec "$dir/m1/uidrive" "$@" ;;
    esac
    case "$*" in
      # The bind prompt, and the site prompt of the part sites on Profile 2, are the prompts
      # of m1stub.sh.
      *Confirm* | *'Always allow'*) exec "$dir/m1/uidrive" "$@" ;;
    esac
    log "uidrive $*"
    ui "$@"
    ;;
  probe) # probe --calls <list> -- lba mcp <flags>
    name=${2##*/}
    name=${name%.json}
    case $name in
      cc4-*-a | cc4-*-b | cc4-press-*) ;;
      cc4-stop)
        log "probe $*"
        stop_status
        exit 0
        ;;
      *) exec "$dir/m1/probe" "$@" ;;
    esac
    log "probe $*"
    log "background pid $$"
    client "$name" "$2"
    ;;
esac
