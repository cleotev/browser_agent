#!/bin/sh
# archive.sh builds the gate archives of M5 and the program lba-next (#481, plan AM2, AM5,
# and AM14). Each archive holds an lbatest build in the archive form of S12 (spec 17.6):
# lba, LICENSE, and NOTICE at the root, with a checksum file beside it. These are no
# release: each lba has the tag, so it reads the scratch variables. lba-next is an lbatest
# build with the next protocol number, through go build -overlay, as build_tools of
# test/acceptance/m1_lifecycle.sh does. make gate-archive runs this script.
#
# Usage: test/gate/archive.sh <bin> <version variable> <next version> <version>...
#
# <bin> is an absolute path, the folder of the gate tools. The script writes only below
# it: <bin>/release/v<version>/lba-<version>-darwin-arm64.tar.gz with its .sha256, and
# install.sh with the line LBA_VERSION="<version>", for each <version>, and <bin>/lba-next
# with the release <next version>. <version variable> is the full name of the Go variable
# that -X stamps. It exits 2 on bad usage and 1 on a failure.

set -eu

fail() {
  printf 'archive.sh: %s\n' "$1" >&2
  exit "${2:-1}"
}

[ $# -ge 4 ] || fail 'usage: archive.sh <bin> <version variable> <next version> <version>...' 2
bin=$1
var=$2
next=$3
shift 3

case $bin in
  /*) ;;
  *) fail "<bin> must be an absolute path, got $bin" 2 ;;
esac
for v in "$next" "$@"; do
  case $v in
    '' | *[!0-9.]*) fail "the version $v has a character that is no digit and no dot" 2 ;;
  esac
done

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
# The overlay file is JSON that printf writes, so a path with a quote or a backslash
# would break it.
case $root$bin in
  *[\"\\]*) fail 'the path of the repository or of <bin> has a quote or a backslash' ;;
esac

export CGO_ENABLED=0
# bsdtar adds a ._ entry for a file with an extended attribute unless this is set.
export COPYFILE_DISABLE=1

# A build with no tag ignores the scratch variables, so it could reach the real Chrome.
# Only a tagged build holds this name.
tagged() {
  grep -aq LBA_TEST_CHROME_HOME "$1" || fail "$1 has no tag lbatest"
}

for v in "$@"; do
  dir=$bin/release/v$v
  stage=$dir/stage
  name=lba-$v-darwin-arm64.tar.gz
  rm -rf "$dir"
  mkdir -p "$stage"
  go build -trimpath -tags lbatest -ldflags "-X $var=$v" -o "$stage/lba" ./cmd/lba
  tagged "$stage/lba"
  cp LICENSE NOTICE "$stage/"
  tar -czf "$dir/$name" -C "$stage" lba LICENSE NOTICE
  (cd "$dir" && shasum -a 256 "$name" > "$name.sha256")
  rm -rf "$stage"
  # The install script of this version (#489, AM14): the root script with the version line
  # of <v>. The rule is the one of extension/scripts/set_version.mjs: one line LBA_VERSION=.
  sed "s/^LBA_VERSION=.*/LBA_VERSION=\"$v\"/" install.sh > "$dir/install.sh"
  [ "$(grep -cxF "LBA_VERSION=\"$v\"" "$dir/install.sh")" = 1 ] || fail "$dir/install.sh has no one line LBA_VERSION=\"$v\""
  printf 'archive.sh: %s\n' "$dir/$name"
done

# lba-next: the constant plus 1, in a copy of the file that the build reads in its place.
env=$root/internal/proto/envelope.go
over=$bin/next-overlay
cur=$(sed -n 's/^const ProtocolVersion = \([0-9][0-9]*\)$/\1/p' "$env")
case $cur in
  '' | *[!0-9]*) fail "no one line const ProtocolVersion = <n> in $env" ;;
esac
new=$((cur + 1))
rm -rf "$over"
mkdir -p "$over"
sed "s/^const ProtocolVersion = $cur\$/const ProtocolVersion = $new/" "$env" > "$over/envelope.go"
grep -qx "const ProtocolVersion = $new" "$over/envelope.go" || fail "the sed of ProtocolVersion changed no line of $env"
printf '{"Replace":{"%s":"%s"}}\n' "$env" "$over/envelope.go" > "$over/overlay.json"
go build -overlay "$over/overlay.json" -tags lbatest -ldflags "-X $var=$next" -o "$bin/lba-next" ./cmd/lba
tagged "$bin/lba-next"
rm -rf "$over"
printf 'archive.sh: %s (protocol %s, release %s)\n' "$bin/lba-next" "$new" "$next"
