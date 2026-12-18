#!/bin/sh
# Installs cmshell on Linux and macOS:
#
#   curl -fsSL https://raw.githubusercontent.com/abhishekkumar236/CMShell/main/install.sh | sh
#
# Downloads the latest release, checks its checksum and puts cmshell in ~/.local/bin.
# Run it again to update. Needs no root.
set -eu

release="https://github.com/abhishekkumar236/CMShell/releases/latest/download"
dir="$HOME/.local/bin"

fail() {
	echo "cmshell install: $1" >&2
	exit 1
}

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "no build for $(uname -s). See https://github.com/abhishekkumar236/CMShell#install" ;;
esac
case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "no build for a $(uname -m) processor. See https://github.com/abhishekkumar236/CMShell#install" ;;
esac
file="cmshell_${os}_${arch}.tar.gz"

# download URL FILE, with curl or wget, whichever the system has.
download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1" || fail "could not download $1"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1" || fail "could not download $1"
	else
		fail "needs curl or wget to download cmshell"
	fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $file ..."
download "$release/$file" "$tmp/$file"
download "$release/checksums.txt" "$tmp/checksums.txt"

# checksums.txt has one "<sha256>  <file name>" line per file.
want="$(grep "  $file\$" "$tmp/checksums.txt" | cut -d' ' -f1)" || true
if command -v sha256sum >/dev/null 2>&1; then
	got="$(sha256sum "$tmp/$file" | cut -d' ' -f1)"
else
	got="$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)" # macOS
fi
[ -n "$want" ] && [ "$want" = "$got" ] || fail "the download of $file does not match its checksum. Nothing was installed."

tar -xzf "$tmp/$file" -C "$tmp" cmshell
mkdir -p "$dir"
# Copy next to the old one, then rename: replacing works even while cmshell is running.
cp "$tmp/cmshell" "$dir/.cmshell.new"
chmod 755 "$dir/.cmshell.new"
mv -f "$dir/.cmshell.new" "$dir/cmshell"

echo
echo "Installed: $("$dir/cmshell" --version)"
case ":$PATH:" in
*":$dir:"*)
	echo "Try it:    cmshell notes.txt"
	;;
*)
	case "${SHELL:-}" in
	*/zsh) rc="$HOME/.zshrc" ;;
	*/bash) rc="$HOME/.bashrc" ;;
	*) rc="$HOME/.profile" ;;
	esac
	echo "$dir is not on your PATH yet. Add it with:"
	echo
	echo "  echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> $rc"
	echo
	echo "then open a new terminal and run: cmshell notes.txt"
	;;
esac
