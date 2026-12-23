#!/bin/sh
# Regenerate <name>.want from a build with gcc alone. -frounding-math keeps gcc
# from computing at translation time what gaston computes at run time.
# Usage: testdata/complex/mkwant.sh name...
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in "$@"; do
	gcc -O0 -frounding-math -w -o "$tmp/p" io.c "$n.c"
	"$tmp/p" > "$n.want"
done
