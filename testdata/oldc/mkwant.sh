#!/bin/sh
# Regenerate <name>.out from gcc: the output, then "exit N".
# Usage: testdata/oldc/mkwant.sh name...
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in "$@"; do
	flags=
	if [ "$n" = trigraph ]; then
		flags=-trigraphs # as in oldCProgramOptions
	fi
	gcc -w $flags -o "$tmp/p" "$n.c"
	status=0
	"$tmp/p" > "$n.out" || status=$?
	echo "exit $status" >> "$n.out"
done
