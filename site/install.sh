#!/bin/sh
# Schism installer for macOS and Linux.
#   curl -fsSL https://schismengine.com/install.sh | sh
# To install from a copy of the site elsewhere, end with: sh -s -- https://SITE
# Set SCHISM_HOME to install somewhere other than ~/.schism.
set -eu

main() {
	base="${1:-https://schismengine.com}"
	base="${base%/}"
	dir="${SCHISM_HOME:-$HOME/.schism}/bin"

	case "$(uname -s)" in
	Darwin) os=macos ;;
	Linux) os=linux ;;
	*) fail "$(uname -s) is not supported here. On Windows, use install.ps1." ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=x64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "$(uname -m) belongs to neither denomination (x86-64 or ARM64)." ;;
	esac
	# A shell running under Rosetta reports x86_64 on Apple silicon.
	if [ "$os" = macos ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || echo 0)" = 1 ]; then
		arch=arm64
	fi

	file="schism-$os-$arch.tar.gz"
	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT
	echo "Fetching $file"
	fetch "$base/dist/$file" "$tmp/$file"
	fetch "$base/dist/SHA256SUMS" "$tmp/SHA256SUMS"

	want="$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/SHA256SUMS")"
	if command -v sha256sum >/dev/null 2>&1; then
		got="$(sha256sum "$tmp/$file" | awk '{ print $1 }')"
	else
		got="$(shasum -a 256 "$tmp/$file" | awk '{ print $1 }')"
	fi
	[ -n "$want" ] && [ "$want" = "$got" ] || fail "checksum mismatch on $file. Nothing was installed."

	tar -xzf "$tmp/$file" -C "$tmp"
	mkdir -p "$dir"
	mv -f "$tmp/schism" "$dir/schism"
	chmod 755 "$dir/schism"
	echo "Installed $("$dir/schism" version) to $dir/schism"

	case ":$PATH:" in
	*":$dir:"*) echo "Begin with: schism new mygame" ;;
	*)
		echo
		echo "Add it to your PATH by putting this line in your shell profile:"
		echo "  export PATH=\"$dir:\$PATH\""
		echo
		echo "Then begin with: schism new mygame"
		;;
	esac
}

fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1" || fail "could not download $1"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1" || fail "could not download $1"
	else
		fail "curl or wget is required"
	fi
}

fail() {
	echo "schism: $*" >&2
	exit 1
}

main "$@"
