#!/bin/sh
# Regenerate the .want files from a build with gcc alone.
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for n in sizes strides widths statics bounds scalars wideint bitfields; do
	gcc -w -o "$tmp/p" $n.c
	"$tmp/p" > $n.want
done
gcc -w -o "$tmp/p" long_double64.c
"$tmp/p" > long_double128.want
# gcc has no -mlong-double-64 for AArch64: write double instead.
sed 's/long double/double/g; s/\([0-9]\)L\b/\1/g; s/__SIZEOF_LONG_DOUBLE__/__SIZEOF_DOUBLE__/; s/LDBL_/DBL_/g' \
	long_double64.c > "$tmp/p.c"
gcc -w -o "$tmp/p" "$tmp/p.c"
"$tmp/p" > long_double64.want
