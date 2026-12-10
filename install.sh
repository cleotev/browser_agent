#!/bin/sh
# install.sh installs the LBA program for the current user, or upgrades it.
#
#   curl -fsSL https://github.com/cleotev/browser_agent/releases/latest/download/install.sh | sh
#
# It asks for no administrator password. It puts the program at ~/.local/bin/lba, and then it
# runs "lba register", which writes the native messaging file of Google Chrome. Its other
# writes are a temp folder and a temp copy of the program, which each exit removes.
# A stop before the rename leaves the old program as it was. A second run is the upgrade.
#
# LBA_INSTALL_BASE: the base URL of the release files. The default is the GitHub
# release of the version below. A mirror or a test server can stand in.

set -eu

# The release that this script installs. The build writes this line from the file VERSION.
LBA_VERSION="0.5.0"

MIN_MACOS=26
CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
DEFAULT_BASE="https://github.com/cleotev/browser_agent/releases/download/v${LBA_VERSION}"
ARCHIVE="lba-${LBA_VERSION}-darwin-arm64.tar.gz"
GUIDE="https://github.com/cleotev/browser_agent#quick-start"

tmp=""
staged=""
NL="
"

cleanup() {
	[ -z "$staged" ] || rm -f "$staged"
	[ -z "$tmp" ] || rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

stop() {
	echo "install.sh: $1" >&2
	echo "The install stopped. Nothing changed." >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || stop "the command $1 is not on this computer."
}

main() {
	# 1. The platform. Each stop comes before any write.
	need uname
	[ "$(uname -s)" = "Darwin" ] || stop "LBA works only on macOS. This system is $(uname -s)."
	need sysctl
	# A shell under Rosetta reports x86_64 on an Apple silicon Mac, so sysctl decides.
	if [ "$(uname -m)" != "arm64" ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || echo 0)" != "1" ]; then
		stop "LBA works only on a Mac with Apple silicon (arm64). This CPU is $(uname -m)."
	fi
	need sw_vers
	macos=$(sw_vers -productVersion 2>/dev/null) || macos=""
	major=${macos%%.*}
	case "$major" in
	'' | *[!0-9]*) stop "the macOS version \"$macos\" is not a number." ;;
	esac
	[ "$major" -ge "$MIN_MACOS" ] || stop "LBA needs macOS $MIN_MACOS or later. This Mac has macOS $macos."
	# ls and not a test of the shell: a gate row gives this stop with a stub on the PATH.
	need ls
	ls "$CHROME" >/dev/null 2>&1 || stop "Google Chrome is not in /Applications. Install Google Chrome, then run this command again."

	for tool in curl shasum tar mktemp mkdir cp mv chmod rm; do
		need "$tool"
	done
	[ -n "${HOME:-}" ] || stop "the variable HOME is empty."

	# 2. The download, in a temp folder that each exit removes.
	base=${LBA_INSTALL_BASE:-$DEFAULT_BASE}
	base=${base%/}
	tmp=$(mktemp -d "${TMPDIR:-/tmp}/lba-install.XXXXXX") || stop "no temp folder."
	echo "Get $ARCHIVE from $base"
	fetch "$base/$ARCHIVE" "$tmp/$ARCHIVE"
	fetch "$base/$ARCHIVE.sha256" "$tmp/$ARCHIVE.sha256"

	# 3. The SHA-256. The first word of the checksum file is the hash.
	read -r want _ <"$tmp/$ARCHIVE.sha256" || true
	got=$(shasum -a 256 "$tmp/$ARCHIVE") || stop "shasum cannot read $ARCHIVE."
	got=${got%% *}
	case "$want" in
	'' | *[!0-9a-f]*) stop "the checksum file of $ARCHIVE is not a SHA-256." ;;
	esac
	[ "${#want}" -eq 64 ] || stop "the checksum file of $ARCHIVE is not a SHA-256."
	[ "$want" = "$got" ] || stop "the SHA-256 of $ARCHIVE is wrong. Wanted $want, got $got."

	# 4. Unpack, and run the new program one time before it replaces the old one.
	mkdir "$tmp/unpack" || stop "no temp folder."
	tar -xzf "$tmp/$ARCHIVE" -C "$tmp/unpack" lba || stop "the archive $ARCHIVE has no file lba."
	chmod 755 "$tmp/unpack/lba" || stop "the program in $ARCHIVE does not run on this Mac."
	new=$("$tmp/unpack/lba" version 2>/dev/null) || stop "the program in $ARCHIVE does not run on this Mac."
	new=${new%%"$NL"*}
	[ "$new" = "lba $LBA_VERSION" ] || stop "the program in $ARCHIVE is \"$new\", not lba $LBA_VERSION."

	# 5. The file. The copy goes into the target folder first, and one rename puts it
	# in place. A process that runs the old program keeps the old file.
	bin="$HOME/.local/bin"
	dest="$bin/lba"
	old=""
	if [ -x "$dest" ]; then
		old=$("$dest" version 2>/dev/null) || old="lba (an older version)"
		old=${old%%"$NL"*}
	fi
	mkdir -p "$bin" || stop "cannot make the folder $bin."
	staged="$bin/.lba-install.$$"
	cp "$tmp/unpack/lba" "$staged" || stop "cannot write in the folder $bin."
	chmod 755 "$staged" || stop "cannot write in the folder $bin."
	mv -f "$staged" "$dest" || stop "cannot put the program at $dest."
	staged=""

	# 6. The native messaging file.
	if ! "$dest" register; then
		echo "install.sh: the program is at $dest, but \"lba register\" failed." >&2
		echo "Run this command when the fault is gone: $dest register" >&2
		exit 1
	fi

	# 7. The result and the next steps.
	echo
	echo "Installed: lba $LBA_VERSION"
	echo "Program:   $dest"
	if [ -n "$old" ]; then
		echo "Before:    $old"
		echo
		echo "This was an upgrade. Start your MCP client again to use the new program."
		echo "Chrome uses the new program after you quit Chrome and start it again."
	fi
	echo
	echo "Next steps:"
	echo "  1. Install the LBA extension in Google Chrome."
	echo "  2. Add LBA to your MCP client. The command of the entry is: $dest mcp"
	echo "The quick start has both steps: $GUIDE"
	# The script changes no shell file. It only prints the line for zsh.
	case ":${PATH:-}:" in
	*":$bin:"* | *":$bin/:"*) ;;
	*)
		echo
		echo "The folder $bin is not on your PATH. To add it for zsh, run this line:"
		echo "  echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.zprofile"
		;;
	esac
}

# fetch gets one URL into one file. The default base permits only https.
fetch() {
	if [ -n "${LBA_INSTALL_BASE:-}" ]; then
		curl -fsSL -o "$2" "$1" || stop "cannot get $1."
	else
		curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -o "$2" "$1" || stop "cannot get $1."
	fi
}

# The whole file must be there before any step runs: "curl | sh" reads it in parts.
main "$@"
