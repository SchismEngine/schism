#!/bin/bash
# Installs Schism from a built site the way a visitor would, then uses it.
#   scripts/check-install.sh site arm64
set -euo pipefail
site="$1" arch="$2" port="${PORT:-8765}"
work="$(mktemp -d)"
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$site" >/dev/null 2>&1 &
server=$!
trap 'kill $server; rm -rf "$work"' EXIT
curl -fsS --retry 20 --retry-connrefused --retry-delay 1 -o "$work/install.sh" "http://127.0.0.1:$port/install.sh"

export SCHISM_HOME="$work/home"
sh "$work/install.sh" "http://127.0.0.1:$port"
schism="$SCHISM_HOME/bin/schism"
cd "$work"
"$schism" new peak --arch "$arch"
echo 50 | "$schism" run "peak/game.$arch.asm" | tee peak.txt
grep -q "THE PEAK" peak.txt
"$schism" new miracle --bourbon --arch "$arch"
for os in macos windows; do
	"$schism" build "miracle/game.$arch.asm" -t "$os-$arch" -o "miracle/$os"
done
echo "Schism works here."
