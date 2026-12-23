#!/bin/sh
# Regenerate <name>.want from a build with gcc alone.
# Usage: testdata/abi/mkwant.sh name...
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in "$@"; do
	if [ -f "$n.c" ]; then src="$n.c"; else src="${n}_caller.c ${n}_callee.c"; fi
	gcc -w -o "$tmp/p" io.c $src
	"$tmp/p" > "$n.want"
done
