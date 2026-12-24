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
	if [ -e "$n.said" ]; then
		# What gcc says of it without being asked: "line: text".
		LC_ALL=C gcc $flags -fsyntax-only "$n.c" 2>&1 |
			sed -n -E "s/^$n\\.c:([0-9]+):[0-9]+: (warning|error): (.*)/\\1: \\3/p" |
			sed -E 's/ \[-W[^]]*\]$//' > "$n.said"
	fi
	if [ -e "$n.pedantic" ]; then
		# What a pedantic gcc says of it: "line: text" for each diagnostic.
		LC_ALL=C gcc -pedantic $flags -fsyntax-only "$n.c" 2>&1 |
			sed -n -E "s/^$n\\.c:([0-9]+):[0-9]+: (warning|error): (.*)/\\1: \\3/p" |
			sed -E 's/ \[-W[^]]*\]$//' > "$n.pedantic"
	fi
done
