#!/bin/sh
# Regenerate the .want files with gcc and the musl that third-party/musl/reference.sh
# builds with it.
set -eu
cd "$(dirname "$0")"
gcc=../../build/musl-ref/sysroot/bin/musl-gcc
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in builtins constants language library; do
	fold=
	[ $n = library ] && fold="-fno-builtin -frounding-math"
	$gcc -static -w $fold -o "$tmp/p" $n.c
	"$tmp/p" > $n.want
done
