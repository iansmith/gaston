#!/bin/sh
# Regenerate <name>.want from a build with gcc alone. -frounding-math keeps gcc
# from computing at translation time what gaston computes at run time.
# <name>_lib.c, if there is one, is a second translation unit of the program.
# Usage: testdata/complex/mkwant.sh name...
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in "$@"; do
	lib=
	if [ -f "${n}_lib.c" ]; then lib="${n}_lib.c"; fi
	gcc -O0 -frounding-math -w -o "$tmp/p" io.c $lib "$n.c"
	"$tmp/p" > "$n.want"
done
