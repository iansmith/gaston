#!/bin/sh
# Regenerate <name>.want from gcc on both sides, linked by the system linker.
# Usage: testdata/abi/mkwant.sh name...
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in "$@"; do
	gcc -w -o "$tmp/p" io.c "$n"_caller.c "$n"_callee.c
	"$tmp/p" > "$n.want"
done
