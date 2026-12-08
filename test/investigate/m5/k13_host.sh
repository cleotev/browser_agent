#!/bin/sh
# The host wrapper of row K13 of the M5 investigation kit (#482). run.sh copies it below
# the scratch root and writes its path into the registration file of a scratch home, so
# the scratch Chrome starts it as the native host. It writes what Chrome gave it to
# <LBA_TEST_ROOT>/inv5/k13-args.txt: the count of the arguments, each argument on a line
# of its own, and the names of the environment variables with no value. Then it runs the
# program that the first line of <LBA_TEST_ROOT>/inv5/k13-lba names, with the same
# arguments, so the host link works.
#
# It reads no file of a Chrome profile, and it runs only with LBA_TEST_ROOT set, which a
# scratch Chrome of the gate passes to its host. README.md in this folder has the row.

set -eu

dir=${LBA_TEST_ROOT:?}/inv5
out=$dir/k13-args.txt

{
  printf 'start\n'
  printf 'argc=%s\n' "$#"
  n=0
  for arg in "$@"; do
    n=$((n + 1))
    printf 'arg%s=%s\n' "$n" "$arg"
  done
  printf 'env_names=%s\n' "$(env | sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=.*/\1/p' | sort | tr '\n' ' ')"
  printf 'end\n'
} >> "$out"

prog=$(head -n 1 "$dir/k13-lba")
exec "$prog" "$@"
