#!/bin/sh
# Install git-board from a GitHub release. It needs neither gh nor a clone.
#
#   curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/guilbep/git-board/main/install.sh | sh -s -- -v v0.14.2 -d ~/bin
#
# Options:
#   -v VERSION  the release's tag, such as v0.14.2 (default: the latest release)
#   -d DIR      the directory to put git-board in (default: ~/.local/bin)
#
# Environment:
#   GIT_BOARD_INSTALL_BASE  the releases' address (default:
#     https://github.com/guilbep/git-board/releases). The tests set it to a
#     local directory (file://...) with the same layout:
#     latest/download/<file> and download/<tag>/<file>.
#
# The script finds the OS and the architecture, downloads checksums.txt and
# git-board_<version>_<os>_<arch>.tar.gz (the names make dist gives), checks
# the archive's SHA-256 sum, and puts git-board in DIR. git runs it as
# `git board` too. On an unsupported platform, a failed download or a wrong
# checksum, it stops and installs nothing. It needs curl or wget, and
# sha256sum or shasum.
set -eu

die() {
	echo "git-board install: $*" >&2
	exit 1
}

base=${GIT_BOARD_INSTALL_BASE:-https://github.com/guilbep/git-board/releases}
version=
dir=${HOME}/.local/bin
while getopts v:d:h opt; do
	case $opt in
	v) version=$OPTARG ;;
	d) dir=$OPTARG ;;
	*)
		echo "usage: install.sh [-v VERSION] [-d DIR]" >&2
		exit 2
		;;
	esac
done

s=$(uname -s)
case $s in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) die "no release for the system $s. Releases are for Linux and macOS. On Windows, download the .zip from https://github.com/guilbep/git-board/releases." ;;
esac
m=$(uname -m)
case $m in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) die "no release for the architecture $m. Releases are for amd64 and arm64." ;;
esac

if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -q -O "$2" "$1"; }
else
	die "needs curl or wget."
fi
if command -v sha256sum >/dev/null 2>&1; then
	sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
	sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
	die "needs sha256sum or shasum."
fi

if [ -n "$version" ]; then
	url=$base/download/$version
else
	url=$base/latest/download
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

fetch "$url/checksums.txt" "$tmp/checksums.txt" || die "cannot download $url/checksums.txt. Nothing installed."
# checksums.txt lists the archives by name, version included: the latest
# release's name comes from it, with no call to GitHub's API.
name=$(awk -v suffix="_${os}_${arch}.tar.gz" 'index($2, "git-board_") == 1 && substr($2, length($2) - length(suffix) + 1) == suffix { print $2; exit }' "$tmp/checksums.txt")
[ -n "$name" ] || die "the release at $url has no archive for $os/$arch. Nothing installed."
want=$(awk -v n="$name" '$2 == n { print $1; exit }' "$tmp/checksums.txt")

fetch "$url/$name" "$tmp/$name" || die "cannot download $url/$name. Nothing installed."
got=$(sha256 "$tmp/$name")
[ "$got" = "$want" ] || die "wrong checksum for $name: got $got, checksums.txt says $want. Nothing installed."

tar -xzf "$tmp/$name" -C "$tmp" || die "cannot unpack $name. Nothing installed."
bin=$tmp/${name%.tar.gz}/git-board
[ -f "$bin" ] || die "$name holds no git-board. Nothing installed."

mkdir -p "$dir"
# A copy, then a rename: a git-board that runs now keeps its file.
cp "$bin" "$dir/.git-board.new"
chmod 755 "$dir/.git-board.new"
mv -f "$dir/.git-board.new" "$dir/git-board"
echo "Installed $dir/git-board: $("$dir/git-board" --version)"

case ":${PATH}:" in
*":$dir:"*) echo "Run it as git-board or git board." ;;
*) echo "$dir is not on your PATH. Add it, then run git-board or git board: export PATH=\"$dir:\$PATH\"" ;;
esac
