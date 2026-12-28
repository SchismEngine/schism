#!/bin/sh
# Builds everything the website serves: six native toolchains, checksums, and
# the WebAssembly assembler. Output goes to site/dist and site/.
set -eu
cd "$(dirname "$0")/.."
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
mkdir -p site/dist

# The notices that must travel with every copy.
{
	echo "Schism, except the sample games:"
	echo
	cat LICENSE
	printf '\n----\n\nThe sample games, including what "schism new" writes:\n\n'
	cat examples/LICENSE
	printf '\n----\n\nSchism is built with Go and contains parts of it:\n\n'
	cat licenses/go.txt
} >"$stage/LICENSE.txt"

pack() { # goos goarch name
	d="$stage/$3"
	mkdir -p "$d"
	exe=schism
	[ "$1" = windows ] && exe=schism.exe
	CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -trimpath -ldflags "-s -w" -o "$d/$exe" ./cmd/schism
	cp "$stage/LICENSE.txt" "$d/"
	if [ "$1" = windows ]; then
		(cd "$d" && zip -qX "../$3.zip" "$exe" LICENSE.txt)
	else
		tar -czf "$stage/$3.tar.gz" -C "$d" "$exe" LICENSE.txt
	fi
}

pids=""
for t in darwin/arm64/macos-arm64 darwin/amd64/macos-x64 linux/amd64/linux-x64 linux/arm64/linux-arm64 windows/amd64/windows-x64 windows/arm64/windows-arm64; do
	IFS=/ read -r os arch name <<-T
		$t
	T
	pack "$os" "$arch" "schism-$name" &
	pids="$pids $!"
done
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o "$stage/schism.wasm" ./cmd/wasm &
pids="$pids $!"
for p in $pids; do wait "$p"; done

mv "$stage"/*.tar.gz "$stage"/*.zip site/dist/
mv "$stage/schism.wasm" site/schism.wasm
mv "$stage/LICENSE.txt" site/LICENSE.txt
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" site/wasm_exec.js
chmod 644 site/LICENSE.txt site/schism.wasm site/wasm_exec.js

# Name the version of each file in its address, so that browsers never pair a
# new page with an old style or script.
for f in style.css main.js; do
	v="$(git hash-object "site/$f" | cut -c1-8)"
	for page in site/index.html site/manual.html; do
		sed "s/\"$f[^\"]*\"/\"$f?v=$v\"/" "$page" >"$stage/page"
		cat "$stage/page" >"$page"
	done
done

cd site/dist
if command -v sha256sum >/dev/null; then sha256sum schism-*; else shasum -a 256 schism-*; fi >SHA256SUMS
ls -l
