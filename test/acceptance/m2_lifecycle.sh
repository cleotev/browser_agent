#!/bin/bash
# The M2.1 gate script of gate step G2: make acceptance-m2-lifecycle drives a real scratch
# Chrome with it, and no person acts (spec 17.1, "Gate runs"; epic #148). It runs after G1.
# test/gate/README.md has the tools.
#
# Usage: test/acceptance/m2_lifecycle.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2_lifecycle.sh
#
# The rows, in order, each with its own scratch Chrome. The tool m2verdict judges each row
# from the folder $LBA_GATE_OUT/g2 (test/acceptance/m2/verdict_rows.go):
#
#   BIND      one record for Default, for the rows that name a profile (as in G1). Then
#             cc1_seed answers the site prompts of the test server in Default (#264). It is
#             no row.
#   UC36     uidrive closes the agent group, and so its one tab, while wait_for runs: the
#             call ends with unknown_tab less than 2 s after the press of Close group. The
#             route is the group route of cc5.sh (the UC15-GROUP route of G3), with the
#             header press of cc5_header. Each press is stamped with cc4verdict --now, the
#             clock of the ts of the audit lines.
#   UC40      scratch setup --ext test/gate/keystub first, then the LBA copy, in Profile 2.
#             keystub claims MacCtrl+Shift+S, so stop-agent of LBA gets no key, and the
#             panel shows the A2 warning (an AX read). Image a2-warning.png.
#   T10-kill  the probe kills the daemon (--kill-after) while its wait_for is open: the
#             audit log has a start line and no end line for that call.
#   END       scratch stop --pass: the real Chrome stayed untouched
#   CC4, CC5, CC7  the chain scripts test/acceptance/m2/cc4.sh, cc5.sh, and cc7.sh, after
#             END, each with its own scratch run. Their images: a3-stopped.png (A3, cc4.sh)
#             and the uc29-*.png of cc5.sh.
#
# Each row prints its line, and the table $LBA_GATE_OUT/M2.1.md gets one row for each in
# the form of test/acceptance/M1.md, under the heading of G2. The run exits 1 when a row
# fails.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of each probe, the SETUP line of UC40, and the STEP lines, and runs no tool.
#
# M1_BIN    As in m2_chrome.sh.
#
# This is the section g2 of the frame in test/acceptance/m1_chrome.sh. It takes the clock
# and the audit read of cc4.sh, the group route of cc5.sh, and the m2_ helpers of
# m2_chrome.sh, which source the frame, so all safety code stays there. It sends no
# signal: the probe kills its own child. Bash 3.2: this script uses no arrays.

set -eu

# m2_chrome.sh comes last: it sources the frame again, which gives back the m1_at_exit of
# the frame in place of the claim lines of cc4.sh and cc5.sh, and then it sets the m1_row
# of the M2.1 table. Its own top level only sets values of G1.
. "$(dirname "${BASH_SOURCE[0]}")/m2/cc4.sh"
. "$(dirname "${BASH_SOURCE[0]}")/m2/cc5.sh"
. "$(dirname "${BASH_SOURCE[0]}")/m2_chrome.sh"

M1_SECTIONS=g2
M1_NOTE_MAX=800

G2_KEYSTUB=test/gate/keystub # A stub extension whose commands key claims MacCtrl+Shift+S.
G2_PROFILE='Profile 2'       # A profile of its own, so keystub comes first there.
G2_PARTS='uc36 uc40 t10-kill'
G2_START_TRIES=60 # M2_POLL apart: about 30 s for the start line of a wait_for.

# g2_list <part> prints the calls of one part. The save names are the names of
# verdict_rows.go. The wait of T10-kill sends and goes on, so the kill after the next step
# finds it open, and the wait_file holds the probe until the start line is in the audit.
g2_list() {
  case $1 in
    uc36)
      m2_join "$(m2_open "$(m2_page empty.html)")" \
        "$(m2_wait wait '"until":"text","value":"LBA-NEVER-UC36","timeout_ms":20000')"
      ;;
    uc40) printf '{"call":"browser_status","timeout":"30s","save":"status"}' ;;
    t10-kill)
      m2_join "$(m2_open "$(m2_page empty.html)")" \
        '{"call":"wait_for","args":{"tab_id":"$tab.tab_id","until":"text","value":"LBA-NEVER-T10","timeout_ms":20000},"timeout":"40s","no_wait":true}' \
        "{\"wait_file\":\"$M2_DIR/t10-kill.go\",\"timeout\":\"60s\"}"
      ;;
    *) return 1 ;;
  esac
}

# g2_flags <part> prints the flags of lba mcp after the client name. UC40 runs on Profile
# 2 alone, so it names no profile.
g2_flags() {
  case $1 in
    uc40) ;;
    *) printf -- '--profile Default' ;;
  esac
}

g2_calls() {
  local CC2_PORT='<port>' M2_DIR='<g2>' part flags
  for part in $G2_PARTS; do
    flags=$(g2_flags "$part")
    printf 'CALLS %s: lba mcp --client-name g2-%s%s: [%s]\n' "$part" "$part" "${flags:+ $flags}" "$(g2_list "$part")"
  done
  printf 'SETUP UC40: scratch setup --ext %s --profile "%s", then scratch setup --ext <ext-a> --profile "%s"\n' \
    "$G2_KEYSTUB" "$G2_PROFILE" "$G2_PROFILE"
}

# g2_until_wait <client> waits for the start line of the wait_for of a client in the audit
# log since m2_mark, so the call is open in the daemon before the step acts on it.
g2_until_wait() {
  local n=0
  until cc4_started "$(m1_audit_file)" "$M2_AT_AUDIT" "$1"; do
    [ "$n" -lt "$G2_START_TRIES" ] || m1_fail "no start line of the wait_for of $1 in the audit log"
    n=$((n + 1))
    sleep "$M2_POLL"
  done
}

# g2_gone is the proof of the route of UC36: the tab and the header left the strip.
g2_gone() { cc5_tab_absent "LBA empty" && cc5_absent --role AXTabGroup --contains g2-uc36; }

# UC36: the press of Close group is stamped before and after, so the verdict reads the end
# of the wait against the moment of the close.
g2_uc36() {
  local before after rc=0
  cc1_open
  m2_mark
  # shellcheck disable=SC2046
  cc2_probe g2/uc36 "$(g2_list uc36)" $(g2_flags uc36) --client-name g2-uc36
  g2_until_wait g2-uc36
  cc5_show_menu g2-uc36 || {
    cc5_evidence g2/uc36-route
    m1_fail "the bubble of the group g2-uc36 did not open ($CC5_ROUTE), see g2/uc36-route.ax"
  }
  before=$(cc4_now)
  cc2_ui press --role AXButton --name "$CC5_ITEM" >> "$LBA_GATE_OUT/uidrive.log" 2>&1 || rc=$?
  after=$(cc4_now)
  printf 'before %s\nafter %s\n' "$before" "$after" > "$M2_DIR/uc36.stamps"
  [ "$rc" = 0 ] || printf 'NOTE UC36: the press of %s exited with %s\n' "$CC5_ITEM" "$rc"
  cc5_until g2_gone || {
    cc5_evidence g2/uc36-route
    m1_fail "the tab LBA empty stayed in the strip after $CC5_ITEM ($CC5_ROUTE), see g2/uc36-route.ax"
  }
  cc2_step_line "$CC2_OUT" 2 > /dev/null || m1_fail "no reply to the wait_for, see $CC2_OUT"
  cc1_close
  m2_keep uc36
  m2_verdict UC36 'uc36.*'
}

# UC40: keystub takes the key first, so stop-agent of LBA gets none. A client keeps the
# panel in its Ready state (A2) while it is read.
g2_uc40() {
  local id
  id=$(m1_scratch setup --ext "$M1_ROOT/$G2_KEYSTUB" --profile "$G2_PROFILE") || m1_fail "scratch setup failed for keystub"
  [ -n "$id" ] && [ "$id" != "$CC2_EXT_ID" ] || m1_fail "keystub gave the extension ID '$id'"
  id=$(m1_scratch setup --ext "$LBA_GATE_OUT/ext-a" --profile "$G2_PROFILE") || m1_fail "scratch setup failed for $G2_PROFILE"
  [ "$id" = "$CC2_EXT_ID" ] || m1_fail "extension ID $id in $G2_PROFILE, want $CC2_EXT_ID"
  cc1_pin "$G2_PROFILE"
  cc2_start "$G2_PROFILE"
  cc1_ready
  # shellcheck disable=SC2046
  cc2_probe g2/uc40 "$(g2_list uc40)" $(g2_flags uc40) --client-name g2-uc40
  cc1_action g2-uc40 g2/uc40
  cc1_panel_wait g2/uc40 'chrome://extensions/shortcuts'
  cc1_shot a2-warning
  cc1_close
  m2_verdict UC40 'uc40-panel.ax. Image for the second subagent: a2-warning.png (A2 Ready, no shortcut key, step UC40)'
}

# T10-kill: the probe runs in the background, so the step can wait for the start line of
# the wait_for before it lets the probe reach its kill. CC2_PROBES holds it, so a failed
# step stops it.
g2_t10_kill() {
  local part=t10-kill pid rc=0
  rm -f -- "$M2_DIR/$part.go"
  cc1_open
  m2_mark
  printf '[%s]\n' "$(g2_list "$part")" > "$M2_DIR/$part.json"
  # shellcheck disable=SC2046
  "$M1_BIN/probe" --calls "$M2_DIR/$part.json" --kill-after 3 -- "$M1_BIN/lba" mcp --client-name g2-t10-kill $(g2_flags "$part") \
    < /dev/null > "$M2_DIR/$part.out" 2> "$M2_DIR/$part.err" &
  pid=$!
  CC2_PROBES="$CC2_PROBES $pid:g2/$part"
  trap cc2_probe_stop EXIT
  g2_until_wait g2-t10-kill
  : > "$M2_DIR/$part.go"
  wait "$pid" || rc=$?
  CC2_PROBES=${CC2_PROBES% "$pid:g2/$part"}
  [ "$rc" = 0 ] || printf 'NOTE T10-kill: the probe exited with %s, see %s\n' "$rc" "$M2_DIR/$part.out"
  cc1_close
  m2_keep "$part"
  m2_verdict T10-kill 't10-kill.*'
}

g2_prereqs() {
  printf 'PREREQ tools m2verdict, cc4verdict, cc5verdict, and cc7verdict: in M1_BIN, from make gate-run-tools\n'
  printf 'PREREQ keystub: %s\n' "$G2_KEYSTUB"
  m2_need m2verdict cc4verdict cc5verdict cc7verdict
  [ "$M1_DRY" = 1 ] || [ -f "$M1_ROOT/$G2_KEYSTUB/manifest.json" ] || m1_fail "no $G2_KEYSTUB/manifest.json"
}

g2_steps() {
  if [ "$M1_DRY" = 1 ]; then
    g2_calls
  else
    m2_start g2 'G2: `make acceptance-m2-lifecycle`'
  fi
  # The END of G1 removed the scratch root, so this run has no record, and UC36 and
  # T10-kill name the profile Default.
  M1_SOFT=0
  m1_step BIND "A record exists for the rows that name a profile" cc1_bind
  # UC36 and T10-kill open a page of the test server on Default. UC40 calls only
  # browser_status, which has no site check, so Profile 2 needs no seed.
  cc1_seed
  M1_SOFT=1 # Each row owns its Chrome, so a failed one hides no later one.
  m1_step UC36 "uidrive closes the tab during wait_for, and the call ends with unknown_tab in less than 2 s" g2_uc36
  m1_step UC40 "scratch setup --ext $G2_KEYSTUB first, then LBA: the panel shows the A2 warning with no shortcut key" g2_uc40
  m1_step T10-kill "A daemon killed during wait_for leaves a start line and no end line" g2_t10_kill
  M1_SOFT=0
}

g2_after() {
  M1_SOFT=1
  m1_step CC4 "test/acceptance/m2/cc4.sh: Stop and Resume by each control, T18, and UC34. Image a3-stopped.png" m2_cc4
  m1_step CC5 "test/acceptance/m2/cc5.sh: group loss and orphans. Images uc29-*.png" m2_cc5
  m1_step CC7 "test/acceptance/m2/cc7.sh: lifecycle and teardown, with T5, UC29, UC34, and UC35" m2_cc7
  M1_SOFT=0
}

[ "${BASH_SOURCE[0]}" != "$0" ] || m2_main "$@"
