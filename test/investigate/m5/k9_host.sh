#!/bin/bash
# The fake host of row K9, part c, of the M5 investigation kit (#482). run.sh copies it
# below the scratch root and writes its path into the registration file of a scratch
# home, so the scratch Chrome starts it as the native host. It speaks native messaging
# with no lba: each frame is a length of 32 bits in the byte order of the computer
# (little-endian on arm64) and then one JSON text.
#
# It reads the hello of the extension, then it sends one host hello, one daemon hello,
# and one tab_open request for the address in the first line of
# <LBA_TEST_ROOT>/inv5/k9c-url. It writes each frame that it reads, one on each line, to
# <LBA_TEST_ROOT>/inv5/k9c-frames.jsonl, until Chrome closes its stdin. It runs only with
# LBA_TEST_ROOT set, which a scratch Chrome of the gate passes to its host. README.md in
# this folder has the row.

set -u

dir=${LBA_TEST_ROOT:?}/inv5
out=$dir/k9c-frames.jsonl
url=$(head -n 1 "$dir/k9c-url")
client=424242
max=1048576 # A longer frame is not read: the script ends.

# send writes one frame: the four bytes of the length, then the text.
send() {
  local body=$1 n
  n=$(printf '%s' "$body" | wc -c | tr -d ' ')
  # shellcheck disable=SC2059
  printf "$(printf '\\%03o\\%03o\\%03o\\%03o' $((n & 255)) $(((n >> 8) & 255)) $(((n >> 16) & 255)) $(((n >> 24) & 255)))"
  printf '%s' "$body"
}

# recv reads one frame and adds it to the file as one line. It returns 1 at the end of
# stdin. dd with a block of 1 byte never reads past the frame.
recv() {
  local head n
  head=$(dd bs=1 count=4 2> /dev/null | od -An -tu1)
  # shellcheck disable=SC2086
  set -- $head
  [ $# = 4 ] || return 1
  n=$(($1 + ($2 << 8) + ($3 << 16) + ($4 << 24)))
  [ "$n" -le "$max" ] || return 1
  dd bs=1 count="$n" 2> /dev/null | tr -d '\n' >> "$out"
  printf '\n' >> "$out"
}

printf 'start %s\n' "$*" >> "$dir/k9c-starts.txt"
recv || exit 0
send '{"v":5,"type":"event","name":"hello","from":"host","protocol_version":5,"lba_version":"0.5.0","host_pid":'$$'}'
send '{"v":5,"type":"event","name":"hello","from":"daemon","client":"'$client'","protocol_version":5,"lba_version":"0.5.0","client_name":"k9-fake-host","client_path":"/k9/fake/host","lists":{}}'
send '{"v":5,"id":"k9c-1","client":"'$client'","type":"request","tool":"tab_open","args":{"url":"'"$url"'"}}'
while recv; do :; done
exit 0
