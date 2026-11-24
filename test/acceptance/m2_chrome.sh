#!/bin/bash
# The M2.1 gate script of gate step G1: make acceptance-m2 drives a real scratch Chrome
# with it, and no person acts (spec 17.1, "Gate runs"; epic #148). test/gate/README.md has
# the tools.
#
# Usage: test/acceptance/m2_chrome.sh [--dry-run]
#        GATE_DRY_RUN=1 test/acceptance/m2_chrome.sh
#
# Each row runs its calls on its own scratch Chrome, reads the far end (the reports of the
# test pages in the server log, the audit log of the daemon, a uidrive list of the window,
# or the output of a command), and prints PASS <id>: <evidence> or FAIL <id>: <reason>.
# The tool m2verdict judges each row from the folder $LBA_GATE_OUT/g1
# (test/acceptance/m2/verdict_rows.go has the files and the checks). The rows, in order:
#
#   T4     two profiles connected (the M1 UC18 route), navigate with no choice: ambiguous_browser,
#          and no request in the server log
#   BIND   one record for Default, for the rows that name a profile (as CC1-BIND of M1)
#   T17    read_page, find Press, and act click on m2/t17.html: no mutation, the same
#          resources, the manifest fetch fails, and a page message gets no reply
#   UC8    read_page filter all on long.html and its cursor; frame_top.html; canvas.html
#   UC9    find Press on click.html: matches with refs, and cdp [] on the end line
#   UC10   double_click, right_click, hover on click.html; a click on the far button of
#          offscreen.html: trusted events, and no mousedown for hover
#   UC11   two acts on one read, a click on the plain link of nav.html, an act on timer.html
#          with quiet_ms 500
#   UC12   type, Meta+A, type, Enter in the form, and 300 characters on keys.html
#   UC13   scroll dy 600, and scroll by the ref of the far button, on offscreen.html
#   UC14   select Banana, then Blood orange
#   UC15   a drag of the box to a point, and of the draggable item to the zone
#   UC19   wait_for text, idle, a 1000 ms limit, and the ref of a disabled button
#   UC20   navigate to the href of the plain, the covered, and the target=_blank link
#   UC21   with --screenshots: screenshot max_width 640, then act at a point of it; with
#          screenshots off: no screenshot in tools/list
#   UC22   an old ref after a navigate: stale_ref
#   UC23   a click of the covered Buy: covered, Cookie banner, no click
#   UC24   a click on a tab that is not in front
#   UC27   act on https://example.com/ and on its frame in frame_foreign.html: each act runs
#          after the allow of the seed, after a wait for the link Learn more of the frame
#   UC37   type on a button and select on a textbox: bad_args with the role
#   UC38   an empty read_page and a find with no match: empty lists with a hint
#   UC39   navigate on https://example.com/ to the href of its link Learn more: link_click
#   UC42   the panel log after act click and act type, with no typed text. Image a1-ready.png
#   UC25   the scripted Go tests of #124 (go test, no Chrome)
#   UC32   investigate toolsize, with and without the screenshots (no Chrome)
#   T20    each tool and action once; each end line of the run in its command row
#   UC31   each page string of the results of the rows above in page
#   T10    each call of the run has a start and an end line, and the password type is masked
#   END    scratch stop --pass: the real Chrome stayed untouched
#   CC1, CC2, CC3, CC6  the chain scripts test/acceptance/m2/cc*.sh, after END, each with
#          its own scratch run. Their images: cc3-popup-group.png and b1-bound.png.
#
# Each row prints its line, and the table $LBA_GATE_OUT/M2.1.md gets one row for each in
# the form of test/acceptance/M1.md. The run exits 1 when a row fails. The rows on
# https://example.com/ need the network, as T1 of M1 does.
#
# After BIND, cc1_seed of the frame runs gaterun seed, which answers "Always allow" at the
# site prompt of 127.0.0.1, localhost, and [::1] on the port of the test server, of
# https://example.com/, and of the host of G1_HREF (#264, A1). So no row waits on a site
# prompt with no person. The seed is no row, so the table gets no row for it.
#
# UC39 (changed 2026-11-21, #200): the href is fixed in G1_HREF, because the HTML of
# https://example.com/ has no <a> now (its script /s.js adds the link), and no tool result
# gives an href. The verdict checks that the live read has the link Learn more.
# test/README.md has the record.
#
# UC27 (changed 2026-11-21, #226): the frame wait ffwait waits for the link Learn more,
# because https://example.com/ has the text Example Domain only in its title now, and
# wait_for does not read a title. The verdict fails the row when the wait does not give
# met: true. test/README.md has the record.
#
# UC27 (changed 2026-11-24, #264): the loopback guard is gone, so each act of the row runs
# after an allow: the seed answers for https://example.com/, the page and the site of its
# frame. Each act gives a result, and its end line has Input.dispatchMouseEvent. The verdict
# fails the row on site_not_allowed. The call list stays. test/README.md has the record.
#
# UC39 (changed 2026-11-24, #264): the site of the page has the saved answer of the seed, so
# the navigate to the href of a stored link takes the link_click path (A17), and its end line
# has an Input command. A server redirect of the href (iana.org to www.iana.org) can end
# that path with direct after its click, and the verdict takes that form too. It fails
# direct with no Input command. The call list stays. test/README.md has the record.
#
# UC25 (changed 2026-11-24, #264): TestM22ValuesRefused has the body of #247. act type_secret
# with a ref and a field and wait_for until user_done pass the checks of the daemon, and an
# unknown value gets the fix that names the values of M2.2. The test kept its name, so
# G1_UC25 and m2.UC25Tests stay. test/README.md has the record.
#
# A dry run (--dry-run, or GATE_DRY_RUN=1 with no argument) prints the PREREQ lines, the
# CALLS line of each probe, and the STEP lines, and runs no tool. The lists show <port>,
# <ext>, and <point> for the values of a run.
#
# M1_BIN    As in m1_chrome.sh. It also needs m2verdict and the verdict tools of the
#           chains, from make gate-run-tools, and investigate, from make investigate-tool.
#
# This is the section g1 of the frame in test/acceptance/m1_chrome.sh, so all safety code
# stays there: the one uidrive caller, the pid rule, soft failures, END, and the lock read.
# test/acceptance/m2_lifecycle.sh sources this file for the m2_ helpers. Bash 3.2: this
# script uses no arrays.

set -eu

. "$(dirname "${BASH_SOURCE[0]}")/m1_chrome.sh"

M1_SECTIONS=g1
M1_NOTE_MAX=800

M2_DIR=        # The evidence folder of the rows, $LBA_GATE_OUT/g1 or g2.
M2_AUDIT_AT=0  # The size of the audit log before the first row.
M2_AT_AUDIT=0  # The sizes of the audit log and the server log before a part, from m2_mark.
M2_AT_LOG=0
M2_AWAIT=      # The reports that a part waits for, set by a row with local.
# The tests rewrite these three by text, so each keeps its exact form: they point M2_CHAINS
# at stub chain scripts and poll faster.
M2_CHAINS=$M1_ROOT/test/acceptance/m2
M2_POLL=0.5
M2_TRIES=20 # M2_POLL apart: about 10 s for the last reports of a part.
G1_POINT='<point>' # The point of UC21, which its first part measures.
# The href of the link Learn more of https://example.com/, for UC39: m2.UC39Href.
G1_HREF='https://iana.org/help/example-domains'
# The scripted tests of UC25: m2.UC25Tests.
G1_UC25='TestActionTableRefusals|TestActRefForms|TestMCPActRefNoEnvelope|TestM22ValuesRefused|TestMCPActFourthRefused|TestLoopActFourthRefused'
# The parts of the rows with a probe, in the order of the run. The client of a part is
# g1-<part>, and g1_list prints its calls.
G1_PARTS='t4 t17 uc8 uc9 uc10-hover uc10-clicks uc10-far uc11 uc12 uc13-dy uc13-ref uc14 uc15 uc19 uc20 uc21-measure uc21 uc21-off uc22 uc23 uc24 uc27 uc37 uc38 uc39 uc42 t20'

# === The table ===

# m1_row replaces the row of the frame, and m1_step is its only caller. It writes the
# table M2.1.md in the form of M1.md, under the heading that m2_table writes.
m1_row() {
  printf '| %s | %s | %s | %s | %s |\n' "$(date +%F)" "$M1_CHROME_VERSION" "$1" "$2" "$3" >> "$LBA_GATE_OUT/M2.1.md"
}

# m2_table <title> starts the table of a run in M2.1.md. The output folder outlives a run,
# so each run adds its own heading and table.
m2_table() {
  printf '\n### %s, %s\n\n| Date | Chrome | ID | Result | Evidence |\n|---|---|---|---|---|\n' "$1" "$(date '+%F %T')" >> "$LBA_GATE_OUT/M2.1.md"
}

# m2_start <dir name> <title> makes the evidence folder of a run, which an earlier run can
# have left, and starts its table. It runs in the main shell before the first row.
m2_start() {
  M2_DIR=${LBA_GATE_OUT:?}/$1
  rm -rf -- "$M2_DIR"
  mkdir -- "$M2_DIR"
  M2_AUDIT_AT=$(m1_size "$(m1_audit_file)")
  m2_table "$2"
}

# m2_need <tool...> fails the run before any Chrome starts when a tool is not in M1_BIN.
# A dry run, and a run with no M1_BIN, which the frame refuses, check nothing.
m2_need() {
  local tool
  [ "$M1_DRY" = 0 ] && [ -n "$M1_BIN" ] || return 0
  for tool in "$@"; do
    [ -x "$M1_BIN/$tool" ] || m1_fail "no tool $M1_BIN/$tool: run make gate-run-tools investigate-tool"
  done
}

# === The parts ===

# m2_settled <bytes> reports whether the server log has stopped and holds each report of
# M2_AWAIT since the size <bytes>. A page sends each report with a fetch of its own, so a
# report can reach the log after the call that caused it.
m2_settled() {
  local since want
  since=$(m1_since "$LBA_GATE_OUT/server.log" "$1")
  for want in $M2_AWAIT; do
    printf '%s\n' "$since" | grep -qF -- "$want" || return 1
  done
}

# m2_settle <bytes> waits until the server log keeps its size for one poll and has the
# reports of M2_AWAIT. This is a sync point, not a check: the verdict reads the log, and
# a miss is a note.
m2_settle() {
  local n=0 size before=-1
  while [ "$n" -lt "$M2_TRIES" ]; do
    size=$(m1_size "$LBA_GATE_OUT/server.log")
    if [ "$size" = "$before" ] && m2_settled "$1"; then
      return 0
    fi
    before=$size
    n=$((n + 1))
    sleep "$M2_POLL"
  done
  printf 'NOTE the server log did not settle after %s polls\n' "$M2_TRIES"
}

# m2_mark takes the sizes of the audit log and the server log before a part. Each step
# runs in a subshell of m1_step, so a mark never reaches another step.
m2_mark() {
  M2_AT_AUDIT=$(m1_size "$(m1_audit_file)")
  M2_AT_LOG=$(m1_size "$LBA_GATE_OUT/server.log")
}

# m2_keep <part> keeps the lines that a part added to the audit log and to the server log
# since m2_mark, after the reports of the part settle.
m2_keep() {
  m2_settle "$M2_AT_LOG"
  m1_since "$(m1_audit_file)" "$M2_AT_AUDIT" > "$M2_DIR/$1.audit.jsonl"
  m1_since "$LBA_GATE_OUT/server.log" "$M2_AT_LOG" > "$M2_DIR/$1.server.log"
}

# m2_probe <part> <client> <list> [flags...] runs one probe in the foreground on lba mcp
# with the client name and the flags, and keeps the part: the call list, the output, and
# the lines that it added to each log. Each call has its own limit, so the probe ends. A
# failed probe is a note, and the verdict names the step that has no reply. --calls stays
# first, because the stub reads the name of the list from it.
m2_probe() {
  local part=$1 client=$2 list=$3 rc=0
  shift 3
  m2_mark
  printf '[%s]\n' "$list" > "$M2_DIR/$part.json"
  "$M1_BIN/probe" --calls "$M2_DIR/$part.json" -- "$M1_BIN/lba" mcp --client-name "$client" "$@" \
    < /dev/null > "$M2_DIR/$part.out" 2> "$M2_DIR/$part.err" || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE %s: the probe exited with %s, see %s\n' "$part" "$rc" "$M2_DIR/$part.out"
  m2_keep "$part"
}

# m2_verdict <id> <evidence> ends a step with the line of m2verdict. The note of a PASS has
# the facts of the verdict and names the evidence in the folder.
m2_verdict() {
  local id=$1 line rc=0 err=$M2_DIR/$1.verdict.err
  line=$("$M1_BIN/m2verdict" "$id" "$M2_DIR" 2> "$err") || rc=$?
  case "$rc:$line" in
    "0:$id PASS "*) m1_note "${line#"$id PASS "}. Evidence: ${M2_DIR##*/}/$2" ;;
    "1:$id FAIL "*) m1_fail "${line#"$id FAIL "}. Evidence: ${M2_DIR##*/}/$2" ;;
    *) m1_fail "m2verdict exited with $rc: $line $(cat -- "$err")" ;;
  esac
}

# === The calls ===
# Each act takes the ref of one item of a read_page by its index, and the verdict checks
# the name of that item, so a list and its verdict cannot drift. 40 s is above the 35 s
# wait of the daemon, so a timeout comes back as a block.

# m2_page <file> prints the URL of a page of test/pages/m2 on the server of the run.
m2_page() { cc1_page "m2/$1"; }

# m2_open <url> [save] prints a tab_open of a URL, saved as tab by default.
m2_open() { printf '{"call":"tab_open","args":{"url":"%s"},"timeout":"40s","save":"%s"}' "$1" "${2:-tab}"; }

# m2_call <tool> <args after tab_id> <save> [tab] prints one call on a saved tab.
m2_call() {
  printf '{"call":"%s","args":{"tab_id":"$%s.tab_id"%s},"timeout":"40s","save":"%s"}' "$1" "${4:-tab}" "${2:+,$2}" "$3"
}

# m2_read <save> [tab] [filter] prints a read_page.
m2_read() { m2_call read_page "\"filter\":\"${3:-interactive}\"" "$1" "${2:-tab}"; }

# m2_act <save> <args> [tab] prints an act.
m2_act() { m2_call act "$2" "$1" "${3:-tab}"; }

# m2_on <save> <read> <index> <action and fields> [tab] prints an act on the ref of one item
# of a read.
m2_on() { m2_act "$1" "$4,\"ref\":\"\$$2.page.items.$3.ref\"" "${5:-tab}"; }

# m2_wait <save> <args> [tab] prints a wait_for.
m2_wait() { m2_call wait_for "$2" "$1" "${3:-tab}"; }

# m2_nav <save> <url> [tab] prints a navigate.
m2_nav() { m2_call navigate "\"url\":\"$2\"" "$1" "${3:-tab}"; }

# m2_tools prints a tools/list.
m2_tools() { printf '{"method":"tools/list","timeout":"30s","save":"tools"}'; }

# m2_join <call...> prints the calls split by commas.
m2_join() {
  local IFS=,
  printf '%s' "$*"
}

# The drags of m2/drag.html, in CSS pixels: no screenshot of the page came before, so a
# point is in CSS pixels (spec 17.3, Tool inputs, rule 2). The box is absolute at 400,40,
# 80 by 80. The item is in the flow at 8,8, 138 wide and about 36 high, and the zone 40
# below it, 204 by 124, so their centres are near 77,26 and 110,146 (test/README.md).
G1_DRAG_BOX='"action":"drag","point":{"x":440,"y":80},"to_point":{"x":600,"y":300}'
G1_DRAG_ITEM='"action":"drag","point":{"x":77,"y":26},"to_point":{"x":110,"y":146}'

# g1_long prints the 300 characters of UC12.
g1_long() {
  local n=0
  while [ "$n" -lt 30 ]; do
    printf '0123456789'
    n=$((n + 1))
  done
}

# g1_list <part> prints the calls of one part. The save names are the names of
# verdict_rows.go.
g1_list() {
  local click='"action":"click"' nav
  nav=$(m2_page nav_target.html)
  case $1 in
    t4) printf '{"call":"navigate","args":{"tab_id":1,"url":"%s?via=t4"},"timeout":"40s","save":"nav"}' "$(m2_page click.html)" ;;
    t17)
      m2_join "$(m2_open "$(m2_page "t17.html?ext=$CC2_EXT_ID")")" "$(m2_read read)" \
        "$(m2_call find '"query":"Press"' find)" "$(m2_on press read 0 "$click")"
      ;;
    uc8)
      m2_join "$(m2_open "$(m2_page long.html)")" "$(m2_read all1 tab all)" \
        "$(m2_call read_page '"filter":"all","cursor":"$all1.result.more_cursor","max_items":500' all2)" \
        "$(m2_open "$(m2_page frame_top.html)" tab2)" \
        "$(m2_wait fwait '"until":"text","value":"Frame name","timeout_ms":10000' tab2)" "$(m2_read frame tab2)" \
        "$(m2_open "$(m2_page canvas.html)" tab3)" "$(m2_read canvas tab3)"
      ;;
    uc9) m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read read)" "$(m2_call find '"query":"Press"' find)" ;;
    uc10-hover) m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read read)" "$(m2_on hover read 0 '"action":"hover"')" ;;
    uc10-clicks)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read read)" \
        "$(m2_on double read 0 '"action":"double_click"')" "$(m2_on right read 0 '"action":"right_click"')"
      ;;
    uc10-far) m2_join "$(m2_open "$(m2_page offscreen.html)")" "$(m2_read read)" "$(m2_on far read 1 "$click")" ;;
    uc11)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read read)" "$(m2_on first read 0 "$click")" \
        "$(m2_on again read 0 "$click")" "$(m2_open "$(m2_page nav.html)" tab2)" "$(m2_read navread tab2)" \
        "$(m2_on link navread 0 "$click" tab2)" "$(m2_open "$(m2_page timer.html)" tab3)" "$(m2_read timerread tab3)" \
        "$(m2_on timer timerread 0 "$click,\"quiet_ms\":500" tab3)"
      ;;
    uc12)
      m2_join "$(m2_open "$(m2_page keys.html)")" "$(m2_read r1)" "$(m2_on abc r1 0 '"action":"type","text":"abc"')" \
        "$(m2_read r2)" "$(m2_on selall r2 0 '"action":"key","key":"a","modifiers":["Meta"]')" \
        "$(m2_read r3)" "$(m2_on x r3 0 '"action":"type","text":"x"')" \
        "$(m2_read r4)" "$(m2_on long r4 2 "\"action\":\"type\",\"text\":\"$(g1_long)\"")" \
        "$(m2_read r5)" "$(m2_on enter r5 2 '"action":"key","key":"Enter"')"
      ;;
    uc13-dy) m2_join "$(m2_open "$(m2_page offscreen.html)")" "$(m2_act scroll '"action":"scroll","dy":600')" ;;
    uc13-ref)
      m2_join "$(m2_open "$(m2_page offscreen.html)")" "$(m2_read read)" "$(m2_on scroll read 1 '"action":"scroll"')" \
        "$(m2_call screenshot '"max_width":2560' shot)"
      ;;
    uc14)
      m2_join "$(m2_open "$(m2_page select.html)")" "$(m2_read r1)" "$(m2_on banana r1 0 '"action":"select","option":"Banana"')" \
        "$(m2_read r2)" "$(m2_on blood r2 0 '"action":"select","option":"Blood orange"')"
      ;;
    uc15) m2_join "$(m2_open "$(m2_page drag.html)")" "$(m2_act box "$G1_DRAG_BOX")" "$(m2_act item "$G1_DRAG_ITEM")" ;;
    uc19)
      m2_join "$(m2_open "$(m2_page delayed.html)")" "$(m2_wait text '"until":"text","value":"LBA-LATER"')" \
        "$(m2_wait idle '"until":"idle"')" "$(m2_wait short '"until":"text","value":"LBA-NEVER-UC19","timeout_ms":1000')" \
        "$(m2_open "$(m2_page delayed.html)" tab2)" "$(m2_read read2 tab2)" \
        "$(m2_wait ref '"until":"ref","value":"$read2.page.items.0.ref"' tab2)"
      ;;
    uc20)
      m2_join "$(m2_open "$(m2_page nav.html)" t1)" "$(m2_read r1 t1)" "$(m2_nav plain "$nav?via=plain" t1)" \
        "$(m2_open "$(m2_page nav.html)" t2)" "$(m2_read r2 t2)" "$(m2_nav covered "$nav?via=covered" t2)" \
        "$(m2_open "$(m2_page nav.html)" t3)" "$(m2_read r3 t3)" "$(m2_nav blank "$nav?via=nav-blank" t3)"
      ;;
    uc21-measure)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read read)" "$(m2_on hover read 0 '"action":"hover"')" \
        "$(m2_call screenshot '"max_width":2560' full)"
      ;;
    uc21)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_tools)" "$(m2_call screenshot '"max_width":640' shot)" \
        "$(m2_act click "$click,\"point\":$G1_POINT")"
      ;;
    uc21-off) m2_tools ;;
    uc22)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read read)" "$(m2_nav nav "$nav?via=uc22")" \
        "$(m2_on stale read 0 "$click")"
      ;;
    uc23) m2_join "$(m2_open "$(m2_page cover.html)")" "$(m2_read read)" "$(m2_on buy read 0 "$click")" ;;
    uc24)
      m2_join "$(m2_open "$(m2_page click.html)")" '{"call":"tab_open","args":{},"timeout":"40s","save":"other"}' \
        "$(m2_read read)" "$(m2_on press read 0 "$click")"
      ;;
    uc27)
      m2_join "$(m2_open https://example.com/ ex)" "$(m2_read exread ex)" "$(m2_on exact exread 0 "$click" ex)" \
        "$(m2_open "$(m2_page frame_foreign.html)" ff)" \
        "$(m2_wait ffwait '"until":"text","value":"Learn more","timeout_ms":15000' ff)" \
        "$(m2_read ffread ff)" "$(m2_on ffact ffread 0 "$click" ff)"
      ;;
    uc37)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read r1)" "$(m2_on type r1 0 '"action":"type","text":"x"')" \
        "$(m2_read r2)" "$(m2_on select r2 1 '"action":"select","option":"x"')"
      ;;
    uc38) m2_join "$(m2_open "$(m2_page empty.html)")" "$(m2_read read)" "$(m2_call find '"query":"zzz"' find)" ;;
    uc39) m2_join "$(m2_open https://example.com/)" "$(m2_read read)" "$(m2_nav nav "$G1_HREF")" ;;
    uc42)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read r1)" "$(m2_on click r1 0 "$click")" "$(m2_read r2)" \
        "$(m2_on type r2 1 "\"action\":\"type\",\"text\":\"LBA-PANEL-TEXT-1\"")" "$(m2_nav away "$nav?via=uc42")"
      ;;
    t20)
      m2_join "$(m2_open "$(m2_page click.html)")" "$(m2_read read)" "$(m2_call find '"query":"Press"' find)" \
        "$(m2_on click read 0 "$click")" "$(m2_on double_click read 0 '"action":"double_click"')" \
        "$(m2_on right_click read 0 '"action":"right_click"')" "$(m2_on hover read 0 '"action":"hover"')" \
        "$(m2_read r2)" "$(m2_on type r2 1 '"action":"type","text":"LBA-T20-1"')" \
        "$(m2_read r3)" "$(m2_on key r3 1 '"action":"key","key":"a"')" \
        "$(m2_read r4)" "$(m2_on password r4 2 '"action":"type","text":"x"')" \
        "$(m2_call screenshot '"max_width":640' screenshot)" "$(m2_wait wait '"until":"idle"')" \
        "$(m2_call page_text '' page_text)" "$(m2_nav navigate "$nav?via=click")" \
        "$(m2_open "$(m2_page select.html)" tab2)" "$(m2_read r5 tab2)" \
        "$(m2_on select r5 0 '"action":"select","option":"Cherry"' tab2)" \
        "$(m2_open "$(m2_page offscreen.html)" tab3)" "$(m2_act scroll '"action":"scroll","dy":300' tab3)" \
        "$(m2_open "$(m2_page drag.html)" tab4)" "$(m2_act drag "$G1_DRAG_BOX" tab4)" \
        "$(m2_open "$(m2_page dialog.html)" tab5)" "$(m2_read r6 tab5)" "$(m2_on alert r6 0 "$click" tab5)" \
        "$(m2_act dialog '"action":"dialog","accept":true' tab5)" '{"call":"tab_list","timeout":"30s","save":"tabs"}' \
        '{"call":"browser_status","timeout":"30s","save":"status"}' "$(m2_call tab_close '' close tab5)"
      ;;
    *) return 1 ;;
  esac
}

# g1_flags <part> prints the flags of lba mcp after the client name. T4 names no profile,
# because its point is the missing choice, and UC21-off has the screenshots off.
g1_flags() {
  case $1 in
    t4) ;;
    uc13-ref | uc21-measure | uc21 | t20) printf -- '--profile Default --screenshots' ;;
    *) printf -- '--profile Default' ;;
  esac
}

# g1_calls prints the calls of each part in a dry run. The locals reach the list functions
# by dynamic scope, as in cc5_calls.
g1_calls() {
  local CC2_PORT='<port>' CC2_EXT_ID='<ext>' part flags
  for part in $G1_PARTS; do
    flags=$(g1_flags "$part")
    printf 'CALLS %s: lba mcp --client-name g1-%s%s: [%s]\n' "$part" "$part" "${flags:+ $flags}" "$(g1_list "$part")"
  done
}

# g1_run <part> runs the probe of one part with its client and flags. The flags have no
# space in a word, so they split on spaces.
g1_run() {
  # shellcheck disable=SC2046
  m2_probe "$1" "g1-$1" "$(g1_list "$1")" $(g1_flags "$1")
}

# g1_row <id> <part...> runs the parts of a row on one Chrome of Default, then its verdict,
# which names the files of each part. Each row owns its Chrome, so a failed one hides no
# later one.
g1_row() {
  local id=$1 part evidence=
  shift
  g1_row_parts "$@"
  for part in "$@"; do
    evidence="${evidence:+$evidence, }$part.*"
  done
  m2_verdict "$id" "$evidence"
}

# === The rows ===

# T4 (UC1): the route of UC18 of M1. A Decline leaves Profile 1 unpaired and connected, so
# a new daemon sees two browsers. The navigate then has no choice.
g1_t4() {
  cc2_unpair
  cc2_start Default
  cc2_settled g1/t4-decline '{"call":"browser_launch","args":{"profile":"Profile 1"},"timeout":"60s"}' --client-name g1-t4-decline
  cc2_click Decline
  cc2_want_step 2 '.code == "bind_declined"' "Decline of Profile 1"
  cc2_no_record
  cc2_probe_end
  m2_mark
  # shellcheck disable=SC2046
  cc2_settled g1/t4 "$(g1_list t4)" $(g1_flags t4) --client-name g1-t4
  cc2_step_line "$CC2_OUT" 2 > /dev/null || m1_fail "no reply to the navigate, see $CC2_OUT"
  cc2_probe_end
  m2_keep t4
  m1_scratch stop
  m2_verdict T4 't4.*'
}

g1_t17() {
  local M2_AWAIT='ev=mutations ev=message'
  g1_row T17 t17
}

g1_uc8() { g1_row UC8 uc8; }
g1_uc9() { g1_row UC9 uc9; }
g1_uc10() { g1_row UC10 uc10-hover uc10-clicks uc10-far; }
g1_uc11() { g1_row UC11 uc11; }
g1_uc12() {
  local M2_AWAIT='ev=submit'
  g1_row UC12 uc12
}
g1_uc13() { g1_row UC13 uc13-dy uc13-ref; }
g1_uc14() { g1_row UC14 uc14; }
g1_uc15() { g1_row UC15 uc15; }
g1_uc19() { g1_row UC19 uc19; }
g1_uc20() { g1_row UC20 uc20; }
g1_uc22() { g1_row UC22 uc22; }
g1_uc23() { g1_row UC23 uc23; }
g1_uc24() { g1_row UC24 uc24; }
g1_uc27() { g1_row UC27 uc27; }
g1_uc37() { g1_row UC37 uc37; }
g1_uc38() { g1_row UC38 uc38; }
g1_uc39() { g1_row UC39 uc39; }

# UC21: the first part measures the centre of Press me and the CSS width of the view, so
# the point of the second part is in the pixels of its screenshot of max_width 640.
g1_uc21() {
  local G1_POINT err=$M2_DIR/uc21-point.err
  cc1_open
  g1_run uc21-measure
  G1_POINT=$("$M1_BIN/m2verdict" point "$M2_DIR" 2> "$err") || m1_fail "no point for UC21: $(cat -- "$err")"
  g1_run uc21
  g1_run uc21-off
  cc1_close
  m2_verdict UC21 'uc21-measure.*, uc21.*, uc21-off.*'
}

# UC42: the client stays while the panel is read. The navigate away takes the typed text
# off the page, so only the panel could show it.
g1_uc42() {
  cc1_pin
  cc1_open
  m2_mark
  # shellcheck disable=SC2046
  cc2_probe g1/uc42 "$(g1_list uc42)" $(g1_flags uc42) --client-name g1-uc42
  cc2_step_line "$CC2_OUT" 6 > /dev/null || m1_fail "no reply to the navigate of uc42, see $CC2_OUT"
  cc1_action g1-uc42 g1/uc42
  cc1_panel_wait g1/uc42 'AXValue="act type"'
  cc1_shot a1-ready
  cc1_close
  m2_keep uc42
  m2_verdict UC42 'uc42.*, uc42-panel.ax. Image for the second subagent: a1-ready.png (A1 Ready, step UC42)'
}

# UC25: the scripted Go tests of #124, with no Chrome.
g1_uc25() {
  local rc=0
  (cd "$M1_ROOT" && go test -count=1 -tags lbatest -v -run "^($G1_UC25)\$" ./internal/daemon/) > "$M2_DIR/uc25.txt" 2>&1 || rc=$?
  [ "$rc" = 0 ] || printf 'NOTE UC25: go test exited with %s, see %s\n' "$rc" "$M2_DIR/uc25.txt"
  m2_verdict UC25 uc25.txt
}

# UC32: make toolsize, which runs lba mcp with and without --screenshots, with no Chrome.
g1_uc32() {
  local rc=0
  "$M1_BIN/investigate" toolsize --lba "$M1_BIN/lba" --probe "$M1_BIN/probe" > "$M2_DIR/uc32.txt" 2> "$M2_DIR/uc32.err" || rc=$?
  [ "$rc" = 0 ] || m1_fail "investigate toolsize exited with $rc: $(cat -- "$M2_DIR/uc32.err")"
  m2_verdict UC32 uc32.txt
}

# T20: its client runs each tool and action once, then the verdict reads every end line of
# the run.
g1_t20() {
  g1_row_parts t20
  g1_run_audit
  m2_verdict T20 't20.*, run.audit.jsonl'
}

# g1_row_parts <part...> runs parts on one Chrome of Default with no verdict.
g1_row_parts() {
  local part
  cc1_open
  for part in "$@"; do
    g1_run "$part"
  done
  cc1_close
}

g1_uc31() { m2_verdict UC31 '*.out'; }

# g1_run_audit keeps every line of the audit log of the rows of the run.
g1_run_audit() { m1_since "$(m1_audit_file)" "$M2_AUDIT_AT" > "$M2_DIR/run.audit.jsonl"; }

# T10: after all rows, before END removes the root. It takes the run audit again, so it
# does not rest on the step T20.
g1_t10() {
  g1_run_audit
  m2_verdict T10 run.audit.jsonl
}

g1_prereqs() {
  printf 'PREREQ tools m2verdict, cc1verdict, cc2verdict, cc3verdict, cc6verdict, and investigate: in M1_BIN, from make gate-run-tools and make investigate-tool\n'
  printf 'PREREQ go: UC25 runs go test on internal/daemon\n'
  printf 'PREREQ network: https://example.com/ for UC27 and UC39\n'
  m2_need m2verdict cc1verdict cc2verdict cc3verdict cc6verdict investigate
  [ "$M1_DRY" = 1 ] || [ -z "$M1_BIN" ] || command -v go > /dev/null || m1_fail "no go in PATH: UC25 needs it"
}

g1_steps() {
  if [ "$M1_DRY" = 1 ]; then
    g1_calls
  else
    m2_start g1 'G1: `make acceptance-m2`'
  fi
  M1_SOFT=1 # Each row owns its Chrome, or none, so a failed one hides no later one.
  m1_step T4 "Two browsers and no choice: navigate gives ambiguous_browser, and no request reaches the page" g1_t4
  M1_SOFT=0 # Each later row needs the record.
  m1_step BIND "A record exists for the rows that name a profile" cc1_bind
  cc1_seed --site https://example.com/ --site "$G1_HREF" # UC27 and UC39 (A1).
  M1_SOFT=1
  m1_step T17 "read_page, find, and act click leave no mutation, no new resource, no manifest, and no reply" g1_t17
  m1_step UC8 "read_page: the cap and the cursor, a frame item, and the canvas hint" g1_uc8
  m1_step UC9 "find answers from the stored tree with no CDP command" g1_uc9
  m1_step UC10 "double_click, right_click, hover, and a far click give trusted events" g1_uc10
  m1_step UC11 "The act result: page_changed, the generation, the items, and quiet_ms" g1_uc11
  m1_step UC12 "type, a Meta+A chord, Enter in a form, and a long type" g1_uc12
  m1_step UC13 "scroll by dy, and by the ref of the far button" g1_uc13
  m1_step UC14 "select Banana, then Blood orange, by type-ahead" g1_uc14
  m1_step UC15 "drag of the box to a point, and of the item to the zone" g1_uc15
  m1_step UC19 "wait_for text, idle, a short limit, and a disabled ref" g1_uc19
  m1_step UC20 "navigate to a link href: link_click, and direct for a covered or a target=_blank link" g1_uc20
  m1_step UC21 "screenshot within max_width, a click at a point of it, and no screenshot with screenshots off" g1_uc21
  m1_step UC22 "An old ref after a navigate gives stale_ref" g1_uc22
  m1_step UC23 "A covered button gives covered with the cover, and no click" g1_uc23
  m1_step UC24 "A click on a tab that is not in front" g1_uc24
  m1_step UC27 "act on a page and a frame that are not loopback runs after an allow" g1_uc27
  m1_step UC37 "type and select on a node of another kind give bad_args with its role" g1_uc37
  m1_step UC38 "An empty read and a find with no match give empty lists and a hint" g1_uc38
  m1_step UC39 "navigate to a link href on an allowed page that is not loopback uses link_click" g1_uc39
  m1_step UC42 "The panel log shows act click and act type with no typed text" g1_uc42
  m1_step UC25 "The scripted Go tests of bad_args and repeated_failure pass" g1_uc25
  m1_step UC32 "tools/list is under 3,000 tokens with and without screenshot" g1_uc32
  m1_step T20 "Each tool and action once, and each command of the run in its row" g1_t20
  m1_step UC31 "Each page string of the results above is in page" g1_uc31
  m1_step T10 "Each call of the run has a start and an end line, and the password type is masked" g1_t10
  M1_SOFT=0
}

# === The chains ===
# Each chain script makes its own scratch run, with its own prepare and END, so the chains
# run after END of this run (the hook <section>_after of the frame). A failed chain hides
# no later one.

# m2_chain <name> runs test/acceptance/m2/<name>.sh and ends the step with its last line,
# CCn PASS or CCn FAIL <reason>. Its lines go to $LBA_GATE_OUT/<name>.log, and to the output
# with two spaces before each. GATE_DRY_RUN is cleared, so a real run stays real.
m2_chain() {
  local name=$1 id log line rc=0 evidence=
  id=$(printf '%s' "$name" | tr '[:lower:]' '[:upper:]')
  log=$LBA_GATE_OUT/$name.log
  (
    set -o pipefail
    GATE_DRY_RUN='' "$M2_CHAINS/$name.sh" 2>&1 | tee -- "$log" | while IFS= read -r line; do printf '  %s\n' "$line"; done
  ) || rc=$?
  line=$(tail -n 1 -- "$log")
  # cc5.sh keeps its files in $LBA_GATE_OUT itself, so only a folder that exists is named.
  [ ! -d "$LBA_GATE_OUT/$name" ] || evidence=". Evidence: $name/"
  case "$rc:$line" in
    "0:$id PASS") m1_note "$line. Lines: $name.log$evidence" ;;
    *":$id FAIL "*) m1_fail "${line#"$id FAIL "}. Lines: $name.log" ;;
    *) m1_fail "$name.sh exited with $rc and the last line: $line. Lines: $name.log" ;;
  esac
}

m2_cc1() { m2_chain cc1; }
m2_cc2() { m2_chain cc2; }
m2_cc3() { m2_chain cc3; }
m2_cc4() { m2_chain cc4; }
m2_cc5() { m2_chain cc5; }
m2_cc6() { m2_chain cc6; }
m2_cc7() { m2_chain cc7; }

g1_after() {
  M1_SOFT=1
  m1_step CC1 "test/acceptance/m2/cc1.sh: real input" m2_cc1
  m1_step CC2 "test/acceptance/m2/cc2.sh: dialogs" m2_cc2
  m1_step CC3 "test/acceptance/m2/cc3.sh: frames and new tabs. Image cc3-popup-group.png" m2_cc3
  m1_step CC6 "test/acceptance/m2/cc6.sh: the profile pick. Image b1-bound.png" m2_cc6
  M1_SOFT=0
}

# m2_main turns GATE_DRY_RUN=1 into --dry-run, as the chain scripts do. An empty first
# argument is a real run in m1_main, so it counts as no argument here too.
m2_main() {
  if [ -z "${1:-}" ] && [ "${GATE_DRY_RUN:-}" = 1 ]; then
    set -- --dry-run
  fi
  m1_main "$@"
}

[ "${BASH_SOURCE[0]}" != "$0" ] || m2_main "$@"
